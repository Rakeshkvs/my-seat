package com.myseat.app

import android.content.Context
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import com.myseat.app.data.ApiException
import com.myseat.app.data.AppSettings
import com.myseat.app.data.BackendApiClient
import com.myseat.app.data.BmsWebViewRelay
import com.myseat.app.data.SettingsStore
import com.myseat.app.fcm.HandoffRouter
import com.myseat.app.model.ChildFormatDTO
import com.myseat.app.model.CityDTO
import com.myseat.app.model.CreateShowtimeWatchRequest
import com.myseat.app.model.DiscoveredMovieDTO
import com.myseat.app.model.DiscoveredShowtimeDTO
import com.myseat.app.model.PatchWatchRequest
import com.myseat.app.model.SeatRules
import com.myseat.app.model.ShowtimeWatchDTO
import com.myseat.app.model.ShowtimesResponse
import com.myseat.app.model.WatchDTO
import com.myseat.app.ui.AddWatchStep
import com.myseat.app.ui.AddWatchUiState
import com.myseat.app.ui.HomeUiState
import com.myseat.app.ui.SeatMapDetailUiState
import com.myseat.app.ui.SettingsUiState
import com.myseat.app.ui.normalizeTheaterFavoriteKey
import com.myseat.app.ui.preview.PreviewFixtures
import com.myseat.app.ui.showtimeFormatKey
import com.myseat.app.ui.showtimeSelectionKey
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import java.net.URI
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

sealed interface Screen {
    data object Home : Screen
    data class AddWatch(val sharedUrl: String? = null) : Screen
    data class Detail(val watchId: String) : Screen
    data object Settings : Screen
}

private data class ShareSessionContext(
    val provider: String = "",
    val kind: String = "",
    val eventCode: String = "",
    val venueCode: String = "",
    val dateCode: String = "",
    val allShowtimes: List<DiscoveredShowtimeDTO> = emptyList()
)

class AppState(
    private val appContext: Context,
    private val settingsStore: SettingsStore,
    private val api: BackendApiClient,
    private val bmsRelay: BmsWebViewRelay,
    private val scope: CoroutineScope
) {
    var currentScreen by mutableStateOf<Screen>(Screen.Home)
        private set

    var homeState by mutableStateOf(HomeUiState())
        private set

    var addWatchState by mutableStateOf(AddWatchUiState())
        private set

    var detailState by mutableStateOf<SeatMapDetailUiState?>(null)
        private set

    var settingsState by mutableStateOf(SettingsUiState())
        private set

    private var currentSettings: AppSettings = settingsStore.load()
    private var shareContext = ShareSessionContext()
    private var cachedShowsByKey = mutableMapOf<String, DiscoveredShowtimeDTO>()
    private var bmsRegionsLoaded = false
    private var districtCitiesLoaded = false
    private var addWatchJob: Job? = null
    private var detailJob: Job? = null
    private var homeRefreshJob: Job? = null

    init {
        syncSettingsUiFromStore()
        addWatchState = addWatchState.copy(favoriteTheaters = currentSettings.favoriteTheaters)
    }

    fun start() {
        val settings = settingsStore.load()
        currentSettings = settings
        syncSettingsUiFromStore()

        if (settings.bearerToken.isBlank()) {
            homeState = homeState.copy(
                backendConnected = false,
                backendLabel = deriveBackendLabel(settings.backendUrl),
                errorMessage = "Configure your Bearer Token in Settings to connect."
            )
            return
        }

        if (settings.cachedFcmToken.isNotBlank()) {
            scope.launch {
                try {
                    api.registerDeviceToken(settings.cachedFcmToken)
                } catch (ce: CancellationException) {
                    throw ce
                } catch (_: Throwable) {
                }
            }
        }
        refreshHomeState()
    }

    fun onFcmTokenObtained(token: String) {
        if (token.isBlank()) return
        val previous = currentSettings.cachedFcmToken
        if (token != previous) {
            settingsStore.saveFcmToken(token)
            currentSettings = settingsStore.load()
        }
        if (currentSettings.bearerToken.isNotBlank()) {
            scope.launch {
                try {
                    api.registerDeviceToken(token)
                } catch (ce: CancellationException) {
                    throw ce
                } catch (_: Throwable) {
                }
            }
        }
    }

    fun navigateBack() {
        when (val screen = currentScreen) {
            is Screen.AddWatch -> {
                if (addWatchState.step == AddWatchStep.SHOWTIMES && !addWatchState.isShareMode) {
                    backToMovies()
                } else {
                    addWatchJob?.cancel()
                    currentScreen = Screen.Home
                }
            }
            is Screen.Detail -> {
                detailJob?.cancel()
                currentScreen = Screen.Home
            }
            is Screen.Settings -> {
                currentScreen = Screen.Home
            }
            Screen.Home -> Unit
        }
    }

    fun backToMovies() {
        addWatchJob?.cancel()
        addWatchState = addWatchState.copy(
            step = AddWatchStep.MOVIES,
            selectedMovie = null,
            selectedMovieTitle = "",
            dates = emptyList(),
            selectedDate = "",
            showtimes = emptyList(),
            availableFormats = emptyList(),
            selectedFormatKey = null,
            selectedShowtimeKeys = emptySet(),
            isLoading = false,
            loadingMessage = "",
            errorMessage = "",
            watchedTheaterCodesForCurrentMovie = emptySet(),
            newShowStatusMessage = null
        )
    }

    // ---- Home actions ----

    fun refreshHomeState() {
        val settings = settingsStore.load()
        currentSettings = settings
        val label = deriveBackendLabel(settings.backendUrl)
        if (settings.bearerToken.isBlank()) {
            homeRefreshJob?.cancel()
            homeState = homeState.copy(
                backendConnected = false,
                backendLabel = label,
                isRefreshing = false,
                errorMessage = "Configure your Bearer Token in Settings to connect."
            )
            return
        }

        homeRefreshJob?.cancel()
        homeState = homeState.copy(isRefreshing = true, errorMessage = "", backendLabel = label)
        homeRefreshJob = scope.launch {
            try {
                val state = api.getState()
                val now = state.serverTimeMs.takeIf { it > 0L } ?: System.currentTimeMillis()
                homeState = homeState.copy(
                    watches = state.watches,
                    showtimeWatches = state.showtimeWatches,
                    providers = state.providers,
                    backendConnected = true,
                    backendLabel = label,
                    isRefreshing = false,
                    errorMessage = "",
                    nowMs = now
                )
                settingsState = settingsState.copy(
                    backendConnected = true,
                    uptimeSec = state.uptimeSec,
                    providers = state.providers,
                    nowMs = now
                )
                detailState?.let { currentDetail ->
                    val updated = state.watches.firstOrNull { it.id == currentDetail.watch.id }
                    if (updated != null) {
                        detailState = currentDetail.copy(watch = updated)
                    }
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                homeState = homeState.copy(
                    backendConnected = false,
                    isRefreshing = false,
                    errorMessage = formatApiError(e)
                )
            }
        }
    }

    fun checkNowFromHome(watchId: String) {
        scope.launch {
            try {
                val resp = api.checkNow(watchId)
                updateWatchInStates(resp.watch)
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                homeState = homeState.copy(errorMessage = formatApiError(e))
            }
        }
    }

    fun togglePauseFromHome(watch: WatchDTO) {
        val nextStatus = if (watch.status == "PAUSED") "ACTIVE" else "PAUSED"
        scope.launch {
            try {
                val resp = api.updateWatch(watch.id, PatchWatchRequest(status = nextStatus))
                updateWatchInStates(resp.watch)
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                homeState = homeState.copy(errorMessage = formatApiError(e))
            }
        }
    }

    fun stopAllForMovie(groupKey: String) {
        scope.launch {
            try {
                api.stopAllForMovie(groupKey)
                refreshHomeState()
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                homeState = homeState.copy(errorMessage = formatApiError(e))
            }
        }
    }

    fun checkShowtimeWatchNow(id: String) {
        scope.launch {
            try {
                val resp = api.checkShowtimeWatchNow(id)
                updateShowtimeWatchInHome(resp.watch)
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                homeState = homeState.copy(errorMessage = formatApiError(e))
            }
        }
    }

    fun deleteShowtimeWatch(id: String) {
        scope.launch {
            try {
                api.deleteShowtimeWatch(id)
                homeState = homeState.copy(
                    showtimeWatches = homeState.showtimeWatches.filterNot { it.id == id }
                )
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                homeState = homeState.copy(errorMessage = formatApiError(e))
            }
        }
    }

    fun refreshMovieGroup(groupKey: String) {
        val activeWatches = homeState.watches.filter { watch ->
            val key = watch.movieGroupKey.ifBlank { "${watch.movieTitle}|${watch.city}" }
            key == groupKey && watch.status == "ACTIVE"
        }
        val activeShowtimeWatches = homeState.showtimeWatches.filter { sw ->
            val key = sw.movieGroupKey.ifBlank { "${sw.movieTitle}|${sw.city}" }
            key == groupKey && sw.status == "ACTIVE"
        }
        if (activeWatches.isEmpty() && activeShowtimeWatches.isEmpty()) {
            refreshHomeState()
            return
        }
        homeRefreshJob?.cancel()
        homeState = homeState.copy(isRefreshing = true, errorMessage = "")
        homeRefreshJob = scope.launch {
            try {
                activeWatches.forEach { watch ->
                    val resp = api.checkNow(watch.id)
                    updateWatchInStates(resp.watch)
                }
                activeShowtimeWatches.forEach { sw ->
                    val resp = api.checkShowtimeWatchNow(sw.id)
                    updateShowtimeWatchInHome(resp.watch)
                }
                refreshHomeState()
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                homeState = homeState.copy(
                    isRefreshing = false,
                    errorMessage = formatApiError(e)
                )
            }
        }
    }

    // ---- Detail actions ----

    fun openWatchDetail(watchId: String) {
        val existing = homeState.watches.firstOrNull { it.id == watchId }
            ?: WatchDTO(id = watchId, provider = "bms", movieTitle = "Loading watch...")
        detailState = SeatMapDetailUiState(
            watch = existing,
            seatMap = null,
            isLoading = true,
            errorMessage = ""
        )
        currentScreen = Screen.Detail(watchId)

        detailJob?.cancel()
        detailJob = scope.launch {
            try {
                val resp = api.getSeatMap(watchId)
                updateWatchInStates(resp.watch)
                if (detailState?.watch?.id == watchId) {
                    detailState = SeatMapDetailUiState(
                        watch = resp.watch,
                        seatMap = resp.seatMap,
                        isLoading = false,
                        errorMessage = ""
                    )
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                if (detailState?.watch?.id == watchId) {
                    detailState = detailState?.copy(
                        isLoading = false,
                        errorMessage = formatApiError(e)
                    )
                }
            }
        }
    }

    fun checkNowInDetail() {
        val current = detailState ?: return
        val targetWatchId = current.watch.id
        detailState = current.copy(isCheckingNow = true, errorMessage = "")
        scope.launch {
            try {
                val resp = api.checkNow(targetWatchId)
                updateWatchInStates(resp.watch)
                if (detailState?.watch?.id == targetWatchId) {
                    detailState = detailState?.copy(
                        watch = resp.watch,
                        seatMap = resp.seatMap ?: detailState?.seatMap,
                        isCheckingNow = false,
                        errorMessage = resp.error
                    )
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                if (detailState?.watch?.id == targetWatchId) {
                    detailState = detailState?.copy(
                        isCheckingNow = false,
                        errorMessage = formatApiError(e)
                    )
                }
            }
        }
    }

    fun updateRulesInDetail(rules: SeatRules, priority: Boolean) {
        val current = detailState ?: return
        val targetWatchId = current.watch.id
        scope.launch {
            try {
                val resp = api.updateWatch(
                    targetWatchId,
                    PatchWatchRequest(rules = rules, priority = priority)
                )
                updateWatchInStates(resp.watch)
                if (detailState?.watch?.id == targetWatchId) {
                    detailState = detailState?.copy(watch = resp.watch, errorMessage = "")
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                if (detailState?.watch?.id == targetWatchId) {
                    detailState = detailState?.copy(errorMessage = formatApiError(e))
                }
            }
        }
    }

    fun togglePauseInDetail() {
        val current = detailState ?: return
        val targetWatchId = current.watch.id
        val nextStatus = if (current.watch.status == "PAUSED") "ACTIVE" else "PAUSED"
        scope.launch {
            try {
                val resp = api.updateWatch(
                    targetWatchId,
                    PatchWatchRequest(status = nextStatus)
                )
                updateWatchInStates(resp.watch)
                if (detailState?.watch?.id == targetWatchId) {
                    detailState = detailState?.copy(watch = resp.watch, errorMessage = "")
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                if (detailState?.watch?.id == targetWatchId) {
                    detailState = detailState?.copy(errorMessage = formatApiError(e))
                }
            }
        }
    }

    fun deleteWatchInDetail() {
        val current = detailState ?: return
        val targetWatchId = current.watch.id
        scope.launch {
            try {
                api.deleteWatch(targetWatchId)
                homeState = homeState.copy(
                    watches = homeState.watches.filterNot { it.id == targetWatchId }
                )
                if (detailState?.watch?.id == targetWatchId) {
                    detailState = null
                    if ((currentScreen as? Screen.Detail)?.watchId == targetWatchId) {
                        currentScreen = Screen.Home
                    }
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                if (detailState?.watch?.id == targetWatchId) {
                    detailState = detailState?.copy(errorMessage = formatApiError(e))
                }
            }
        }
    }

    fun openProviderAppFromDetail() {
        val current = detailState ?: return
        val watch = current.watch
        if (watch.provider.equals("bms", ignoreCase = true)) {
            HandoffRouter.openBmsSeatLayout(appContext, watch.handoff, watch.id)
        } else {
            val slug = watch.citySlug.ifBlank { currentSettings.homeCitySlug }
            val launched = HandoffRouter.openDistrictApp(
                appContext,
                slug,
                watch.handoff.districtContentId
            )
            if (!launched) {
                detailState = current.copy(
                    errorMessage = "Could not open District app or movie page (missing content ID or browser)."
                )
            }
        }
    }

    fun openInChromeFromDetail() {
        val current = detailState ?: return
        val launched = HandoffRouter.openDistrictWebSeatMapInChrome(appContext, current.watch.handoff)
        if (!launched) {
            detailState = current.copy(
                errorMessage = "Could not open District seat map in Chrome (missing session handoff details or browser)."
            )
        }
    }

    // ---- Add Watch (Browse & Share) ----

    fun openAddWatchBrowse() {
        currentSettings = settingsStore.load()
        val homeCity = currentSettings.toCityDto()
        cachedShowsByKey.clear()
        shareContext = ShareSessionContext()
        addWatchState = AddWatchUiState(
            isShareMode = false,
            sharedUrl = "",
            step = AddWatchStep.MOVIES,
            selectedCity = homeCity,
            availableCities = mergeCityLists(addWatchState.availableCities, listOf(homeCity)),
            selectedProvider = addWatchState.selectedProvider.ifBlank { "bms" },
            rules = currentSettings.defaultRules,
            priority = false,
            favoriteTheaters = currentSettings.favoriteTheaters
        )
        currentScreen = Screen.AddWatch(sharedUrl = null)
        loadMoviesForCurrentSelection()
    }

    fun openSharedUrl(url: String) {
        if (!isAllowedShareUrl(url)) {
            openInvalidShare(url)
            return
        }
        currentSettings = settingsStore.load()
        val homeCity = currentSettings.toCityDto()
        cachedShowsByKey.clear()
        shareContext = ShareSessionContext()
        val initialProvider = if (isBmsUrl(url)) "bms" else "district"

        addWatchState = AddWatchUiState(
            isShareMode = true,
            sharedUrl = url,
            step = AddWatchStep.SHOWTIMES,
            selectedCity = homeCity,
            availableCities = mergeCityLists(addWatchState.availableCities, listOf(homeCity)),
            selectedProvider = initialProvider,
            rules = currentSettings.defaultRules,
            priority = false,
            favoriteTheaters = currentSettings.favoriteTheaters,
            isLoading = true,
            loadingMessage = "Resolving shared link...",
            errorMessage = ""
        )
        currentScreen = Screen.AddWatch(sharedUrl = url)
        resolveSharedLinkInternal(url)
    }

    fun openInvalidShare(rawText: String) {
        currentSettings = settingsStore.load()
        addWatchState = AddWatchUiState(
            isShareMode = true,
            sharedUrl = rawText,
            step = AddWatchStep.SHOWTIMES,
            selectedCity = currentSettings.toCityDto(),
            rules = currentSettings.defaultRules,
            favoriteTheaters = currentSettings.favoriteTheaters,
            isLoading = false,
            errorMessage = "Could not find a valid BookMyShow or District URL in the shared message."
        )
        currentScreen = Screen.AddWatch(sharedUrl = rawText)
    }

    fun selectAddWatchCity(city: CityDTO) {
        addWatchJob?.cancel()
        addWatchState = addWatchState.copy(
            step = AddWatchStep.MOVIES,
            selectedCity = city,
            selectedMovie = null,
            selectedMovieTitle = "",
            showtimes = emptyList(),
            dates = emptyList(),
            selectedDate = "",
            availableFormats = emptyList(),
            selectedFormatKey = null,
            selectedShowtimeKeys = emptySet(),
            cityCinemas = emptyList(),
            isLoadingCinemas = false,
            watchedTheaterCodesForCurrentMovie = emptySet(),
            newShowStatusMessage = null,
            errorMessage = ""
        )
        loadMoviesForCurrentSelection()
    }

    fun selectAddWatchProvider(provider: String) {
        if (addWatchState.selectedProvider.equals(provider, ignoreCase = true)) return
        addWatchState = addWatchState.copy(
            selectedProvider = provider,
            movies = emptyList(),
            selectedMovie = null,
            showtimes = emptyList(),
            dates = emptyList(),
            selectedDate = "",
            availableFormats = emptyList(),
            selectedFormatKey = null,
            selectedShowtimeKeys = emptySet(),
            watchedTheaterCodesForCurrentMovie = emptySet(),
            newShowStatusMessage = null,
            searchQuery = "",
            errorMessage = ""
        )
        loadMoviesForCurrentSelection()
    }

    fun updateSearchQuery(query: String) {
        addWatchState = addWatchState.copy(searchQuery = query)
    }

    fun selectMovie(movie: DiscoveredMovieDTO) {
        val isBms = movie.provider.equals("bms", ignoreCase = true)
        val defaultDate = if (isBms) todayIstCompact() else todayIstIso()
        addWatchState = addWatchState.copy(
            step = AddWatchStep.SHOWTIMES,
            selectedProvider = movie.provider,
            selectedMovie = movie,
            selectedMovieTitle = movie.title,
            dates = emptyList(),
            selectedDate = defaultDate,
            showtimes = emptyList(),
            availableFormats = emptyList(),
            selectedFormatKey = null,
            selectedShowtimeKeys = emptySet(),
            watchedTheaterCodesForCurrentMovie = existingWatchedTheaterCodes(movie.movieId, defaultDate),
            newShowStatusMessage = null,
            errorMessage = ""
        )
        loadShowtimesForDate(defaultDate)
    }

    fun selectShowtimeDate(date: String) {
        val movieId = addWatchState.selectedMovie?.movieId
            ?: addWatchState.showtimes.firstOrNull()?.movieId
            ?: shareContext.eventCode
        addWatchState = addWatchState.copy(
            selectedDate = date,
            watchedTheaterCodesForCurrentMovie = existingWatchedTheaterCodes(movieId, date),
            newShowStatusMessage = null,
            errorMessage = ""
        )
        loadShowtimesForDate(date)
    }

    fun loadDistrictCinemasForCurrentCity() {
        val city = addWatchState.selectedCity
        if (addWatchState.isLoadingCinemas) return
        addWatchState = addWatchState.copy(isLoadingCinemas = true, errorMessage = "")
        scope.launch {
            try {
                val resp = api.discoverDistrictCinemas(city.name)
                if (addWatchState.selectedCity.slug.equals(city.slug, ignoreCase = true)) {
                    addWatchState = addWatchState.copy(
                        cityCinemas = resp.cinemas,
                        isLoadingCinemas = false
                    )
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                addWatchState = addWatchState.copy(
                    isLoadingCinemas = false,
                    errorMessage = formatApiError(e)
                )
            }
        }
    }

    fun watchTheaterForNewShows(
        venueCode: String,
        venueName: String,
        knownSessionIds: List<String>
    ) {
        val snapshot = addWatchState
        val movie = snapshot.selectedMovie
        val firstShow = snapshot.showtimes.firstOrNull()
        val movieTitle = movie?.title?.ifBlank { snapshot.selectedMovieTitle }
            ?: snapshot.selectedMovieTitle.ifBlank { firstShow?.movieTitle.orEmpty() }
        val movieId = movie?.movieId?.ifBlank { firstShow?.movieId.orEmpty() }
            ?: firstShow?.movieId?.ifBlank { shareContext.eventCode }
            ?: shareContext.eventCode
        val contentId = movie?.contentId?.ifBlank { firstShow?.contentId.orEmpty() }
            ?: firstShow?.contentId.orEmpty()
        val showDate = snapshot.selectedDate.ifBlank { todayIstIso() }
        val city = snapshot.selectedCity

        if (movieTitle.isBlank() || movieId.isBlank()) {
            addWatchState = addWatchState.copy(
                errorMessage = "Missing District movie details to create a new-show watch."
            )
            return
        }

        val req = CreateShowtimeWatchRequest(
            provider = "district",
            movieTitle = movieTitle,
            movieId = movieId,
            contentId = contentId,
            city = city.name,
            citySlug = city.slug,
            cityId = city.id,
            venueCode = venueCode,
            venueName = venueName,
            showDate = showDate,
            knownSessionIds = knownSessionIds
        )

        scope.launch {
            try {
                val resp = api.createShowtimeWatch(req)
                addWatchState = addWatchState.copy(
                    watchedTheaterCodesForCurrentMovie = addWatchState.watchedTheaterCodesForCurrentMovie + venueCode,
                    newShowStatusMessage = "Watching $venueName for new shows",
                    errorMessage = ""
                )
                updateShowtimeWatchInHome(resp.watch)
                refreshHomeState()
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                addWatchState = addWatchState.copy(errorMessage = formatApiError(e))
            }
        }
    }

    fun selectShowtimeFormat(formatKey: String?) {
        addWatchState = addWatchState.copy(selectedFormatKey = formatKey)
    }

    fun toggleShowtimeSelection(show: DiscoveredShowtimeDTO) {
        val key = showtimeSelectionKey(show)
        val currentKeys = addWatchState.selectedShowtimeKeys
        val nextKeys = if (key in currentKeys) {
            currentKeys - key
        } else {
            cachedShowsByKey[key] = show
            currentKeys + key
        }
        addWatchState = addWatchState.copy(selectedShowtimeKeys = nextKeys)
    }

    fun clearShowtimeSelection() {
        addWatchState = addWatchState.copy(selectedShowtimeKeys = emptySet())
    }

    fun updateAddWatchRules(rules: SeatRules) {
        addWatchState = addWatchState.copy(rules = rules)
    }

    fun updateAddWatchPriority(priority: Boolean) {
        addWatchState = addWatchState.copy(priority = priority)
    }

    fun toggleFavoriteTheater(venueName: String) {
        val key = normalizeTheaterFavoriteKey(venueName)
        if (key.isEmpty()) return
        val current = addWatchState.favoriteTheaters
        val updated = if (key in current) current - key else current + key
        settingsStore.saveFavoriteTheaters(updated)
        currentSettings = currentSettings.copy(favoriteTheaters = updated)
        addWatchState = addWatchState.copy(favoriteTheaters = updated)
    }

    fun submitSelectedWatches() {
        val keys = addWatchState.selectedShowtimeKeys
        if (keys.isEmpty() || addWatchState.isSubmitting) return

        val shows = keys.mapNotNull { key ->
            cachedShowsByKey[key] ?: addWatchState.showtimes.firstOrNull { showtimeSelectionKey(it) == key }
        }
        if (shows.isEmpty()) return

        addWatchState = addWatchState.copy(isSubmitting = true, errorMessage = "")
        scope.launch {
            try {
                api.createWatchesBulk(
                    shows = shows,
                    rules = addWatchState.rules,
                    priority = addWatchState.priority
                )
                addWatchState = addWatchState.copy(isSubmitting = false)
                currentScreen = Screen.Home
                refreshHomeState()
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                addWatchState = addWatchState.copy(
                    isSubmitting = false,
                    errorMessage = formatApiError(e)
                )
            }
        }
    }

    fun retryAddWatch() {
        when {
            addWatchState.isShareMode && addWatchState.sharedUrl.isNotBlank() && shareContext.provider.isBlank() -> {
                resolveSharedLinkInternal(addWatchState.sharedUrl)
            }
            addWatchState.step == AddWatchStep.SHOWTIMES -> {
                val date = addWatchState.selectedDate.ifBlank {
                    if (addWatchState.selectedProvider.equals("bms", true)) todayIstCompact() else todayIstIso()
                }
                loadShowtimesForDate(date)
            }
            else -> loadMoviesForCurrentSelection()
        }
    }

    private fun loadMoviesForCurrentSelection() {
        val provider = addWatchState.selectedProvider
        addWatchJob?.cancel()
        addWatchJob = scope.launch {
            addWatchState = addWatchState.copy(
                isLoading = true,
                loadingMessage = if (provider.equals("bms", true)) {
                    "Loading BookMyShow movies via device..."
                } else {
                    "Loading District movies..."
                },
                errorMessage = ""
            )

            try {
                if (provider.equals("bms", ignoreCase = true)) {
                    if (!bmsRegionsLoaded) {
                        try {
                            val regionsJson = bmsRelay.fetchRegionsJson()
                            val parsedRegions = api.parseBmsRegions(regionsJson).cities
                            if (parsedRegions.isNotEmpty()) {
                                bmsRegionsLoaded = true
                                val merged = mergeCityLists(addWatchState.availableCities, parsedRegions)
                                val refreshedCity = merged.firstOrNull {
                                    it.slug.equals(addWatchState.selectedCity.slug, ignoreCase = true)
                                } ?: addWatchState.selectedCity
                                addWatchState = addWatchState.copy(
                                    availableCities = merged,
                                    selectedCity = refreshedCity
                                )
                            }
                        } catch (ce: CancellationException) {
                            throw ce
                        } catch (_: Throwable) {
                        }
                    }

                    val slug = addWatchState.selectedCity.slug.ifBlank { "hyderabad" }
                    val collected = linkedMapOf<String, DiscoveredMovieDTO>()

                    val page1Json = bmsRelay.fetchMoviesPageJson(regionSlug = slug, scrollId = null, pageId = 1)
                    var parsed = api.parseBmsMovies(pages = listOf(page1Json), regionSlug = slug)
                    parsed.movies.forEach { collected.putIfAbsent(it.movieId, it) }

                    var pageNum = 2
                    while (parsed.nextScrollId.isNotBlank() && pageNum <= 8) {
                        val nextJson = bmsRelay.fetchMoviesPageJson(
                            regionSlug = slug,
                            scrollId = parsed.nextScrollId,
                            pageId = pageNum
                        )
                        val nextParsed = api.parseBmsMovies(pages = listOf(nextJson), regionSlug = slug)
                        nextParsed.movies.forEach { collected.putIfAbsent(it.movieId, it) }
                        if (nextParsed.movies.isEmpty() || nextParsed.nextScrollId.isBlank()) {
                            break
                        }
                        parsed = nextParsed
                        pageNum++
                    }

                    addWatchState = addWatchState.copy(
                        movies = collected.values.toList(),
                        isLoading = false,
                        loadingMessage = ""
                    )
                } else {
                    if (!districtCitiesLoaded) {
                        try {
                            val distCities = api.discoverDistrictCities().cities
                            if (distCities.isNotEmpty()) {
                                districtCitiesLoaded = true
                                val merged = mergeCityLists(addWatchState.availableCities, distCities)
                                val refreshedCity = merged.firstOrNull {
                                    it.slug.equals(addWatchState.selectedCity.slug, ignoreCase = true)
                                } ?: addWatchState.selectedCity
                                addWatchState = addWatchState.copy(
                                    availableCities = merged,
                                    selectedCity = refreshedCity
                                )
                            }
                        } catch (ce: CancellationException) {
                            throw ce
                        } catch (_: Throwable) {
                        }
                    }
                    val resp = api.discoverDistrictMovies(city = addWatchState.selectedCity.name)
                    addWatchState = addWatchState.copy(
                        movies = resp.movies,
                        isLoading = false,
                        loadingMessage = ""
                    )
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                addWatchState = addWatchState.copy(
                    isLoading = false,
                    loadingMessage = "",
                    errorMessage = formatApiError(e)
                )
            }
        }
    }

    private fun loadShowtimesForDate(date: String) {
        val stateSnapshot = addWatchState
        if (!stateSnapshot.isShareMode && stateSnapshot.selectedMovie == null) {
            addWatchState = addWatchState.copy(isLoading = false, loadingMessage = "")
            return
        }
        val city = stateSnapshot.selectedCity
        addWatchJob?.cancel()
        addWatchJob = scope.launch {
            addWatchState = addWatchState.copy(
                isLoading = true,
                loadingMessage = if (stateSnapshot.selectedProvider.equals("bms", true)) {
                    "Fetching BookMyShow showtimes via device..."
                } else {
                    "Fetching District showtimes..."
                },
                errorMessage = ""
            )

            try {
                if (stateSnapshot.isShareMode) {
                    if (shareContext.provider.equals("bms", ignoreCase = true)) {
                        val regionCode = city.regionCode.ifBlank { "HYD" }
                        if (shareContext.kind == "show" &&
                            shareContext.venueCode.isNotBlank() &&
                            shareContext.eventCode.isNotBlank()
                        ) {
                            val raw = bmsRelay.fetchSeatLayoutPrimaryJson(
                                eventCode = shareContext.eventCode,
                                dateCode = date,
                                regionCode = regionCode,
                                venueCode = shareContext.venueCode
                            )
                            var parsed = api.parseBmsShowtimes("primary", raw, city.name, city.slug, regionCode)
                            val initialDates = parsed.dates.ifEmpty { addWatchState.dates.ifEmpty { listOf(date) } }
                            val effectiveDate = if (date in initialDates) date else initialDates.first()
                            if (parsed.showtimes.isEmpty() && effectiveDate != date && effectiveDate.isNotBlank()) {
                                val retryRaw = bmsRelay.fetchSeatLayoutPrimaryJson(
                                    eventCode = shareContext.eventCode,
                                    dateCode = effectiveDate,
                                    regionCode = regionCode,
                                    venueCode = shareContext.venueCode
                                )
                                parsed = api.parseBmsShowtimes("primary", retryRaw, city.name, city.slug, regionCode)
                            }
                            val availableDates = parsed.dates.ifEmpty { initialDates }.distinct().sorted()
                            val filtered = filterShowsByDateIfPresent(parsed.showtimes, effectiveDate)
                            val formats = parsed.formats.ifEmpty { deriveFormatsFromShowtimes(filtered) }
                            cacheShows(filtered)
                            addWatchState = addWatchState.copy(
                                selectedMovieTitle = parsed.movieTitle.ifBlank { addWatchState.selectedMovieTitle },
                                dates = availableDates,
                                selectedDate = effectiveDate,
                                showtimes = filtered,
                                availableFormats = formats,
                                selectedFormatKey = retainValidFormatKey(addWatchState.selectedFormatKey, filtered),
                                isLoading = false,
                                loadingMessage = ""
                            )
                        } else {
                            val eventCode = shareContext.eventCode
                            val raw = bmsRelay.fetchShowtimesByEventJson(
                                eventCode = eventCode,
                                dateCode = date,
                                regionCode = regionCode
                            )
                            var parsed = api.parseBmsShowtimes("byevent", raw, city.name, city.slug, regionCode)
                            val initialDates = parsed.dates.ifEmpty { addWatchState.dates.ifEmpty { listOf(date) } }
                            val effectiveDate = if (date in initialDates) date else initialDates.first()
                            if (parsed.showtimes.isEmpty() && effectiveDate != date && effectiveDate.isNotBlank()) {
                                val retryRaw = bmsRelay.fetchShowtimesByEventJson(
                                    eventCode = eventCode,
                                    dateCode = effectiveDate,
                                    regionCode = regionCode
                                )
                                parsed = api.parseBmsShowtimes("byevent", retryRaw, city.name, city.slug, regionCode)
                            }
                            val merged = fetchBmsShowtimesWithChildFormats(
                                primaryEventCode = eventCode,
                                primaryResp = parsed,
                                effectiveDate = effectiveDate,
                                city = city,
                                regionCode = regionCode
                            )
                            val finalDates = (merged.dates + addWatchState.dates).filter { it.isNotBlank() }.distinct().sorted()
                                .ifEmpty { listOf(effectiveDate) }
                            cacheShows(merged.showtimes)
                            addWatchState = addWatchState.copy(
                                selectedMovieTitle = merged.movieTitle.ifBlank { addWatchState.selectedMovieTitle },
                                dates = finalDates,
                                selectedDate = effectiveDate,
                                showtimes = merged.showtimes,
                                availableFormats = merged.formats,
                                selectedFormatKey = retainValidFormatKey(addWatchState.selectedFormatKey, merged.showtimes),
                                isLoading = false,
                                loadingMessage = ""
                            )
                        }
                    } else {
                        val districtMovieId = shareContext.eventCode.ifBlank {
                            shareContext.allShowtimes.firstOrNull { it.movieId.isNotBlank() }?.movieId.orEmpty()
                        }
                        if (shareContext.kind != "cinema" && districtMovieId.isNotBlank()) {
                            var resp = api.discoverDistrictShowtimes(
                                city = city.name,
                                movieId = districtMovieId,
                                date = date
                            )
                            val initialDates = resp.dates.ifEmpty { addWatchState.dates.ifEmpty { listOf(date) } }
                            val effectiveDate = if (date in initialDates) date else initialDates.first()
                            if (resp.showtimes.isEmpty() && effectiveDate != date && effectiveDate.isNotBlank()) {
                                resp = api.discoverDistrictShowtimes(
                                    city = city.name,
                                    movieId = districtMovieId,
                                    date = effectiveDate
                                )
                            }
                            val availableDates = resp.dates.ifEmpty { initialDates }.distinct()
                            val filtered = filterShowsByDateIfPresent(resp.showtimes, effectiveDate)
                            val formats = deriveFormatsFromShowtimes(filtered)
                            cacheShows(filtered)
                            addWatchState = addWatchState.copy(
                                selectedMovieTitle = resp.movieTitle.ifBlank { addWatchState.selectedMovieTitle },
                                dates = availableDates,
                                selectedDate = effectiveDate,
                                showtimes = filtered,
                                availableFormats = formats,
                                selectedFormatKey = retainValidFormatKey(addWatchState.selectedFormatKey, filtered),
                                isLoading = false,
                                loadingMessage = ""
                            )
                        } else {
                            val filtered = filterShowsByDateIfPresent(shareContext.allShowtimes, date)
                            val formats = deriveFormatsFromShowtimes(filtered)
                            cacheShows(filtered)
                            addWatchState = addWatchState.copy(
                                selectedDate = date,
                                showtimes = filtered,
                                availableFormats = formats,
                                selectedFormatKey = retainValidFormatKey(addWatchState.selectedFormatKey, filtered),
                                isLoading = false,
                                loadingMessage = ""
                            )
                        }
                    }
                    return@launch
                }

                val movie = stateSnapshot.selectedMovie
                if (movie == null) {
                    addWatchState = addWatchState.copy(isLoading = false, loadingMessage = "")
                    return@launch
                }

                if (movie.provider.equals("bms", ignoreCase = true)) {
                    val regionCode = city.regionCode.ifBlank { "HYD" }
                    val (activeEventCode, primaryParsed) = fetchBmsPrimaryByEvent(
                        eventCode = movie.movieId,
                        dateCode = date,
                        city = city,
                        regionCode = regionCode,
                        synopsisUrl = movie.ctaUrl
                    )
                    var parsed = primaryParsed
                    val initialDates = parsed.dates.ifEmpty { listOf(date) }
                    val effectiveDate = if (date in initialDates) date else initialDates.first()
                    if (parsed.showtimes.isEmpty() && effectiveDate != date && effectiveDate.isNotBlank()) {
                        val retryRaw = bmsRelay.fetchShowtimesByEventJson(
                            eventCode = activeEventCode,
                            dateCode = effectiveDate,
                            regionCode = regionCode
                        )
                        parsed = api.parseBmsShowtimes(
                            kind = "byevent",
                            rawJson = retryRaw,
                            city = city.name,
                            citySlug = city.slug,
                            regionCode = regionCode
                        )
                    }
                    val merged = fetchBmsShowtimesWithChildFormats(
                        primaryEventCode = activeEventCode,
                        primaryResp = parsed,
                        effectiveDate = effectiveDate,
                        city = city,
                        regionCode = regionCode
                    )
                    cacheShows(merged.showtimes)
                    addWatchState = addWatchState.copy(
                        selectedMovie = if (activeEventCode != movie.movieId) movie.copy(movieId = activeEventCode) else movie,
                        selectedMovieTitle = merged.movieTitle.ifBlank { movie.title },
                        dates = merged.dates,
                        selectedDate = effectiveDate,
                        showtimes = merged.showtimes,
                        availableFormats = merged.formats,
                        selectedFormatKey = retainValidFormatKey(addWatchState.selectedFormatKey, merged.showtimes),
                        isLoading = false,
                        loadingMessage = ""
                    )
                } else {
                    var resp = api.discoverDistrictShowtimes(
                        city = city.name,
                        movieId = movie.movieId,
                        date = date
                    )
                    val initialDates = resp.dates.ifEmpty { listOf(date) }
                    val effectiveDate = if (date in initialDates) date else initialDates.first()
                    if (resp.showtimes.isEmpty() && effectiveDate != date && effectiveDate.isNotBlank()) {
                        resp = api.discoverDistrictShowtimes(
                            city = city.name,
                            movieId = movie.movieId,
                            date = effectiveDate
                        )
                    }
                    val availableDates = resp.dates.ifEmpty { initialDates }.distinct()
                    val filtered = filterShowsByDateIfPresent(resp.showtimes, effectiveDate)
                    val formats = deriveFormatsFromShowtimes(filtered)
                    cacheShows(filtered)
                    addWatchState = addWatchState.copy(
                        selectedMovieTitle = resp.movieTitle.ifBlank { movie.title },
                        dates = availableDates,
                        selectedDate = effectiveDate,
                        showtimes = filtered,
                        availableFormats = formats,
                        selectedFormatKey = retainValidFormatKey(addWatchState.selectedFormatKey, filtered),
                        isLoading = false,
                        loadingMessage = ""
                    )
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                addWatchState = addWatchState.copy(
                    isLoading = false,
                    loadingMessage = "",
                    errorMessage = formatApiError(e)
                )
            }
        }
    }

    private suspend fun fetchBmsPrimaryByEvent(
        eventCode: String,
        dateCode: String,
        city: CityDTO,
        regionCode: String,
        synopsisUrl: String
    ): Pair<String, ShowtimesResponse> {
        val rawJson = bmsRelay.fetchShowtimesByEventJson(
            eventCode = eventCode,
            dateCode = dateCode,
            regionCode = regionCode
        )
        val parsed = api.parseBmsShowtimes(
            kind = "byevent",
            rawJson = rawJson,
            city = city.name,
            citySlug = city.slug,
            regionCode = regionCode
        )
        if (parsed.showtimes.isNotEmpty() || parsed.formats.isNotEmpty()) {
            return eventCode to parsed
        }

        // Some cities open alternate formats (e.g. 3D/IMAX/regional) before the default parent eventCode.
        val pageUrl = synopsisUrl.takeIf { BmsWebViewRelay.isBmsWebHost(it) }
            ?: "https://in.bookmyshow.com/${city.slug.ifBlank { "hyderabad" }}/movies/-/$eventCode"
        val altCodes = try {
            bmsRelay.fetchMovieFormatEventCodes(pageUrl)
        } catch (ce: CancellationException) {
            throw ce
        } catch (_: Throwable) {
            emptyList()
        }

        for (altCode in altCodes) {
            if (altCode.equals(eventCode, ignoreCase = true)) continue
            val altParsed = try {
                val altRaw = bmsRelay.fetchShowtimesByEventJson(
                    eventCode = altCode,
                    dateCode = dateCode,
                    regionCode = regionCode
                )
                api.parseBmsShowtimes(
                    kind = "byevent",
                    rawJson = altRaw,
                    city = city.name,
                    citySlug = city.slug,
                    regionCode = regionCode
                )
            } catch (ce: CancellationException) {
                throw ce
            } catch (_: Throwable) {
                null
            }
            if (altParsed != null && (altParsed.showtimes.isNotEmpty() || altParsed.formats.isNotEmpty())) {
                return altCode to altParsed
            }
        }
        return eventCode to parsed
    }

    private suspend fun fetchBmsShowtimesWithChildFormats(
        primaryEventCode: String,
        primaryResp: ShowtimesResponse,
        effectiveDate: String,
        city: CityDTO,
        regionCode: String
    ): MergedShowtimesResult {
        val responses = mutableListOf(primaryResp)
        if (primaryResp.formats.size > 1) {
            val childCodes = primaryResp.formats
                .map { it.eventCode.trim() }
                .filter { it.isNotBlank() }
                .distinctBy { it.uppercase(Locale.US) }
                .take(12)
                .filterNot { it.equals(primaryEventCode.trim(), ignoreCase = true) }

            for (childCode in childCodes) {
                val childResp = try {
                    val childRaw = bmsRelay.fetchShowtimesByEventJson(
                        eventCode = childCode,
                        dateCode = effectiveDate,
                        regionCode = regionCode
                    )
                    api.parseBmsShowtimes(
                        kind = "byevent",
                        rawJson = childRaw,
                        city = city.name,
                        citySlug = city.slug,
                        regionCode = regionCode
                    )
                } catch (ce: CancellationException) {
                    throw ce
                } catch (_: Throwable) {
                    null
                }
                if (childResp != null) {
                    responses.add(childResp)
                }
            }
        }
        return mergeShowtimesResponses(responses, effectiveDate)
    }

    private fun resolveSharedLinkInternal(url: String) {
        val initialCity = addWatchState.selectedCity
        addWatchJob?.cancel()
        addWatchJob = scope.launch {
            try {
                var targetUrl = url
                if (isBmsShortUrl(url)) {
                    addWatchState = addWatchState.copy(
                        isLoading = true,
                        loadingMessage = "Expanding BookMyShow short link...",
                        errorMessage = ""
                    )
                    targetUrl = bmsRelay.resolveRedirectUrl(url)
                    if (!isAllowedShareUrl(targetUrl)) {
                        throw IllegalArgumentException("Redirected URL is not a valid BookMyShow or District link")
                    }
                }

                addWatchState = addWatchState.copy(
                    isLoading = true,
                    loadingMessage = "Resolving shared link...",
                    errorMessage = ""
                )
                val resolved = api.resolveShare(
                    url = targetUrl,
                    city = initialCity.name,
                    citySlug = initialCity.slug
                )

                val provider = resolved.provider.ifBlank {
                    if (isBmsUrl(targetUrl)) "bms" else "district"
                }

                if (provider.equals("bms", ignoreCase = true) &&
                    resolved.citySlug.isNotBlank() &&
                    !bmsRegionsLoaded &&
                    addWatchState.availableCities.none { it.slug.equals(resolved.citySlug, ignoreCase = true) }
                ) {
                    try {
                        val regionsJson = bmsRelay.fetchRegionsJson()
                        val parsedRegions = api.parseBmsRegions(regionsJson).cities
                        if (parsedRegions.isNotEmpty()) {
                            bmsRegionsLoaded = true
                            val merged = mergeCityLists(addWatchState.availableCities, parsedRegions)
                            addWatchState = addWatchState.copy(availableCities = merged)
                        }
                    } catch (ce: CancellationException) {
                        throw ce
                    } catch (_: Throwable) {
                    }
                }

                val city = resolveCityFromSlug(
                    citySlug = resolved.citySlug,
                    fallbackCity = initialCity,
                    availableCities = addWatchState.availableCities,
                    showtimes = resolved.showtimes
                )
                if (city != addWatchState.selectedCity) {
                    addWatchState = addWatchState.copy(
                        selectedCity = city,
                        availableCities = mergeCityLists(addWatchState.availableCities, listOf(city))
                    )
                }

                if (provider.equals("bms", ignoreCase = true)) {
                    val regionCode = city.regionCode.ifBlank { "HYD" }
                    val dateCode = resolved.dateCode.ifBlank { todayIstCompact() }
                    shareContext = ShareSessionContext(
                        provider = "bms",
                        kind = resolved.kind,
                        eventCode = resolved.eventCode,
                        venueCode = resolved.venueCode,
                        dateCode = dateCode,
                        allShowtimes = resolved.showtimes
                    )

                    if (resolved.showtimes.isNotEmpty()) {
                        val availableDates = resolved.dates.ifEmpty { listOf(dateCode) }.distinct().sorted()
                        val selectedDate = if (dateCode in availableDates) dateCode else availableDates.first()
                        val filtered = filterShowsByDateIfPresent(resolved.showtimes, selectedDate)
                        val formats = deriveFormatsFromShowtimes(filtered)
                        cacheShows(filtered)
                        addWatchState = addWatchState.copy(
                            selectedProvider = "bms",
                            selectedMovieTitle = resolved.movieTitle,
                            dates = availableDates,
                            selectedDate = selectedDate,
                            showtimes = filtered,
                            availableFormats = formats,
                            selectedFormatKey = null,
                            isLoading = false,
                            loadingMessage = ""
                        )
                        return@launch
                    }

                    if (resolved.kind == "show" &&
                        resolved.eventCode.isNotBlank() &&
                        resolved.venueCode.isNotBlank()
                    ) {
                        addWatchState = addWatchState.copy(
                            loadingMessage = "Fetching BookMyShow showtimes via device..."
                        )
                        val raw = bmsRelay.fetchSeatLayoutPrimaryJson(
                            eventCode = resolved.eventCode,
                            dateCode = dateCode,
                            regionCode = regionCode,
                            venueCode = resolved.venueCode
                        )
                        var parsed = api.parseBmsShowtimes("primary", raw, city.name, city.slug, regionCode)
                        val initialDates = parsed.dates.ifEmpty { listOf(dateCode) }
                        val selectedDate = if (dateCode in initialDates) dateCode else initialDates.first()
                        if (parsed.showtimes.isEmpty() && selectedDate != dateCode && selectedDate.isNotBlank()) {
                            val retryRaw = bmsRelay.fetchSeatLayoutPrimaryJson(
                                eventCode = resolved.eventCode,
                                dateCode = selectedDate,
                                regionCode = regionCode,
                                venueCode = resolved.venueCode
                            )
                            parsed = api.parseBmsShowtimes("primary", retryRaw, city.name, city.slug, regionCode)
                        }
                        val availableDates = parsed.dates.ifEmpty { initialDates }.distinct().sorted()
                        val filtered = filterShowsByDateIfPresent(parsed.showtimes, selectedDate)
                        val formats = parsed.formats.ifEmpty { deriveFormatsFromShowtimes(filtered) }
                        cacheShows(filtered)
                        addWatchState = addWatchState.copy(
                            selectedProvider = "bms",
                            selectedMovieTitle = parsed.movieTitle.ifBlank { resolved.movieTitle },
                            dates = availableDates,
                            selectedDate = selectedDate,
                            showtimes = filtered,
                            availableFormats = formats,
                            selectedFormatKey = null,
                            isLoading = false,
                            loadingMessage = ""
                        )
                    } else if (resolved.eventCode.isNotBlank()) {
                        addWatchState = addWatchState.copy(
                            loadingMessage = "Fetching BookMyShow showtimes via device..."
                        )
                        val (activeEventCode, primaryParsed) = fetchBmsPrimaryByEvent(
                            eventCode = resolved.eventCode,
                            dateCode = dateCode,
                            city = city,
                            regionCode = regionCode,
                            synopsisUrl = targetUrl
                        )
                        var parsed = primaryParsed
                        val initialDates = parsed.dates.ifEmpty { listOf(dateCode) }
                        val selectedDate = if (dateCode in initialDates) dateCode else initialDates.first()
                        if (parsed.showtimes.isEmpty() && selectedDate != dateCode && selectedDate.isNotBlank()) {
                            val retryRaw = bmsRelay.fetchShowtimesByEventJson(
                                eventCode = activeEventCode,
                                dateCode = selectedDate,
                                regionCode = regionCode
                            )
                            parsed = api.parseBmsShowtimes("byevent", retryRaw, city.name, city.slug, regionCode)
                        }
                        val merged = fetchBmsShowtimesWithChildFormats(
                            primaryEventCode = activeEventCode,
                            primaryResp = parsed,
                            effectiveDate = selectedDate,
                            city = city,
                            regionCode = regionCode
                        )
                        shareContext = shareContext.copy(eventCode = activeEventCode)
                        cacheShows(merged.showtimes)
                        addWatchState = addWatchState.copy(
                            selectedProvider = "bms",
                            selectedMovieTitle = merged.movieTitle.ifBlank { resolved.movieTitle },
                            dates = merged.dates,
                            selectedDate = selectedDate,
                            showtimes = merged.showtimes,
                            availableFormats = merged.formats,
                            selectedFormatKey = null,
                            isLoading = false,
                            loadingMessage = ""
                        )
                    } else {
                        addWatchState = addWatchState.copy(
                            selectedProvider = "bms",
                            isLoading = false,
                            loadingMessage = "",
                            errorMessage = "BookMyShow cinema-only links don't include a movie. Please share a movie or showtime link, or browse in-app."
                        )
                    }
                } else {
                    val availableDates = resolved.dates.ifEmpty {
                        resolved.showtimes.mapNotNull { it.showDate.takeIf(String::isNotBlank) }.distinct()
                    }.distinct()
                    val selectedDate = availableDates.firstOrNull() ?: todayIstIso()
                    var showtimes = resolved.showtimes
                    var movieTitle = resolved.movieTitle
                    var finalDates = availableDates
                    if (showtimes.isEmpty() && resolved.kind != "cinema" && resolved.eventCode.isNotBlank()) {
                        val fetched = api.discoverDistrictShowtimes(
                            city = city.name,
                            movieId = resolved.eventCode,
                            date = selectedDate
                        )
                        showtimes = fetched.showtimes
                        if (movieTitle.isBlank()) movieTitle = fetched.movieTitle
                        if (fetched.dates.isNotEmpty()) finalDates = fetched.dates.distinct()
                    }
                    shareContext = ShareSessionContext(
                        provider = "district",
                        kind = resolved.kind,
                        eventCode = resolved.eventCode,
                        venueCode = resolved.venueCode,
                        dateCode = selectedDate,
                        allShowtimes = showtimes
                    )
                    val filtered = filterShowsByDateIfPresent(showtimes, selectedDate)
                    val formats = deriveFormatsFromShowtimes(filtered)
                    cacheShows(filtered)
                    addWatchState = addWatchState.copy(
                        selectedProvider = "district",
                        selectedMovieTitle = movieTitle,
                        dates = finalDates,
                        selectedDate = selectedDate,
                        showtimes = filtered,
                        availableFormats = formats,
                        selectedFormatKey = null,
                        isLoading = false,
                        loadingMessage = ""
                    )
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                addWatchState = addWatchState.copy(
                    isLoading = false,
                    loadingMessage = "",
                    errorMessage = formatApiError(e)
                )
            }
        }
    }

    // ---- Settings & Diagnostics ----

    fun openSettings() {
        syncSettingsUiFromStore()
        currentScreen = Screen.Settings
        refreshDiagnostics()
    }

    fun updateBackendUrl(url: String) {
        settingsState = settingsState.copy(
            backendUrl = url,
            connectionTestSuccess = null,
            connectionTestMessage = ""
        )
        persistSettingsFromUi()
    }

    fun updateBearerToken(token: String) {
        settingsState = settingsState.copy(
            bearerToken = token,
            connectionTestSuccess = null,
            connectionTestMessage = ""
        )
        persistSettingsFromUi()
    }

    fun updateHomeCity(city: CityDTO) {
        settingsState = settingsState.copy(homeCity = city)
        persistSettingsFromUi()
    }

    fun updateDefaultRules(rules: SeatRules) {
        settingsState = settingsState.copy(defaultRules = rules)
        persistSettingsFromUi()
    }

    fun updateBmsCookieOverride(cookie: String) {
        settingsState = settingsState.copy(bmsCookieOverride = cookie)
    }

    fun updateDistrictCookieOverride(cookie: String) {
        settingsState = settingsState.copy(districtCookieOverride = cookie)
    }

    fun testConnection() {
        persistSettingsFromUi()
        settingsState = settingsState.copy(
            isTestingConnection = true,
            connectionTestSuccess = null,
            connectionTestMessage = ""
        )
        scope.launch {
            try {
                val health = api.health()
                if (!health.ok) {
                    settingsState = settingsState.copy(
                        isTestingConnection = false,
                        connectionTestSuccess = false,
                        connectionTestMessage = "Health check returned ok=false",
                        backendConnected = false
                    )
                    return@launch
                }

                if (currentSettings.bearerToken.isNotBlank()) {
                    val state = api.getState()
                    val now = state.serverTimeMs.takeIf { it > 0L } ?: System.currentTimeMillis()
                    if (currentSettings.cachedFcmToken.isNotBlank()) {
                        try {
                            api.registerDeviceToken(currentSettings.cachedFcmToken)
                        } catch (ce: CancellationException) {
                            throw ce
                        } catch (_: Throwable) {
                        }
                    }
                    settingsState = settingsState.copy(
                        isTestingConnection = false,
                        connectionTestSuccess = true,
                        connectionTestMessage = "Connected · uptime ${formatUptimeCompact(health.uptimeSec)}",
                        backendConnected = true,
                        uptimeSec = state.uptimeSec,
                        providers = state.providers,
                        nowMs = now
                    )
                    homeState = homeState.copy(
                        watches = state.watches,
                        showtimeWatches = state.showtimeWatches,
                        providers = state.providers,
                        backendConnected = true,
                        backendLabel = deriveBackendLabel(currentSettings.backendUrl),
                        errorMessage = "",
                        nowMs = now
                    )
                } else {
                    settingsState = settingsState.copy(
                        isTestingConnection = false,
                        connectionTestSuccess = true,
                        connectionTestMessage = "Health OK · add Bearer token to sync",
                        backendConnected = true,
                        uptimeSec = health.uptimeSec
                    )
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                settingsState = settingsState.copy(
                    isTestingConnection = false,
                    connectionTestSuccess = false,
                    connectionTestMessage = formatApiError(e),
                    backendConnected = false
                )
            }
        }
    }

    fun refreshDiagnostics() {
        if (currentSettings.bearerToken.isBlank()) return
        scope.launch {
            try {
                val state = api.getState()
                val now = state.serverTimeMs.takeIf { it > 0L } ?: System.currentTimeMillis()
                settingsState = settingsState.copy(
                    backendConnected = true,
                    uptimeSec = state.uptimeSec,
                    providers = state.providers,
                    nowMs = now
                )
                homeState = homeState.copy(
                    watches = state.watches,
                    showtimeWatches = state.showtimeWatches,
                    providers = state.providers,
                    backendConnected = true,
                    backendLabel = deriveBackendLabel(currentSettings.backendUrl),
                    errorMessage = "",
                    nowMs = now
                )
            } catch (ce: CancellationException) {
                throw ce
            } catch (_: Exception) {
                settingsState = settingsState.copy(backendConnected = false)
            }
        }
    }

    fun saveCookieOverride(provider: String, cookie: String) {
        settingsState = settingsState.copy(isSavingCookie = true)
        scope.launch {
            try {
                api.updateCookies(provider, cookie.trim())
                settingsState = settingsState.copy(isSavingCookie = false)
                refreshDiagnostics()
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                settingsState = settingsState.copy(
                    isSavingCookie = false,
                    connectionTestSuccess = false,
                    connectionTestMessage = formatApiError(e)
                )
            }
        }
    }

    // ---- Helpers ----

    private fun syncSettingsUiFromStore() {
        val loaded = settingsStore.load()
        currentSettings = loaded
        settingsState = settingsState.copy(
            backendUrl = loaded.backendUrl,
            bearerToken = loaded.bearerToken,
            homeCity = loaded.toCityDto(),
            defaultRules = loaded.defaultRules
        )
    }

    private fun persistSettingsFromUi() {
        val next = currentSettings.copy(
            backendUrl = settingsState.backendUrl.trim(),
            bearerToken = settingsState.bearerToken.trim(),
            homeCityName = settingsState.homeCity.name.trim(),
            homeCitySlug = settingsState.homeCity.slug.trim(),
            homeCityId = settingsState.homeCity.id,
            homeRegionCode = settingsState.homeCity.regionCode.trim(),
            defaultRules = settingsState.defaultRules
        )
        currentSettings = next
        settingsStore.save(next)
    }

    private fun updateWatchInStates(updated: WatchDTO) {
        val currentList = homeState.watches
        val exists = currentList.any { it.id == updated.id }
        val nextList = if (exists) {
            currentList.map { if (it.id == updated.id) updated else it }
        } else {
            listOf(updated) + currentList
        }
        homeState = homeState.copy(watches = nextList)
        if (detailState?.watch?.id == updated.id) {
            detailState = detailState?.copy(watch = updated)
        }
    }

    private fun updateShowtimeWatchInHome(updated: ShowtimeWatchDTO) {
        val currentList = homeState.showtimeWatches
        val exists = currentList.any { it.id == updated.id }
        val nextList = if (exists) {
            currentList.map { if (it.id == updated.id) updated else it }
        } else {
            listOf(updated) + currentList
        }
        homeState = homeState.copy(showtimeWatches = nextList)
    }

    private fun existingWatchedTheaterCodes(movieId: String, showDate: String): Set<String> {
        if (movieId.isBlank() || showDate.isBlank()) return emptySet()
        return homeState.showtimeWatches
            .filter { it.movieId == movieId && it.showDate == showDate && it.status == "ACTIVE" }
            .mapTo(mutableSetOf()) { it.venueCode }
    }

    private fun cacheShows(shows: List<DiscoveredShowtimeDTO>) {
        shows.forEach { show ->
            cachedShowsByKey[showtimeSelectionKey(show)] = show
        }
    }

    companion object {
        private val IST_ZONE: ZoneId = ZoneId.of("Asia/Kolkata")
        private val COMPACT_DATE: DateTimeFormatter = DateTimeFormatter.ofPattern("yyyyMMdd", Locale.US)
        private val ISO_DATE: DateTimeFormatter = DateTimeFormatter.ofPattern("yyyy-MM-dd", Locale.US)

        internal data class MergedShowtimesResult(
            val movieTitle: String,
            val dates: List<String>,
            val showtimes: List<DiscoveredShowtimeDTO>,
            val formats: List<ChildFormatDTO>
        )

        internal fun todayIstCompact(): String = LocalDate.now(IST_ZONE).format(COMPACT_DATE)

        internal fun todayIstIso(): String = LocalDate.now(IST_ZONE).format(ISO_DATE)

        private fun extractHttpsHost(url: String): String? {
            val trimmed = url.trim()
            val parsed = try {
                java.net.URL(trimmed)
            } catch (_: Exception) {
                return null
            }
            if (!parsed.protocol.equals("https", ignoreCase = true)) return null
            if (!parsed.userInfo.isNullOrEmpty()) return null
            return parsed.host?.lowercase(Locale.US)?.takeIf { it.isNotBlank() }
        }

        internal fun isBmsUrl(url: String): Boolean {
            val host = extractHttpsHost(url) ?: return false
            return host == "bookmy.show" ||
                host == "in.bookmyshow.com" ||
                host == "bookmyshow.com" ||
                host == "www.bookmyshow.com"
        }

        internal fun isBmsShortUrl(url: String): Boolean {
            val host = extractHttpsHost(url) ?: return false
            return host == "bookmy.show"
        }

        internal fun isDistrictUrl(url: String): Boolean {
            val host = extractHttpsHost(url) ?: return false
            return host == "district.in" || host == "www.district.in"
        }

        internal fun isAllowedShareUrl(url: String): Boolean =
            isBmsUrl(url) || isDistrictUrl(url)

        internal fun filterShowsByDateIfPresent(
            shows: List<DiscoveredShowtimeDTO>,
            selectedDate: String
        ): List<DiscoveredShowtimeDTO> {
            if (selectedDate.isBlank() || shows.isEmpty()) return shows
            val hasDateMetadata = shows.any { it.dateCode.isNotBlank() || it.showDate.isNotBlank() }
            if (!hasDateMetadata) return shows
            return shows.filter { it.dateCode == selectedDate || it.showDate == selectedDate }
        }

        internal fun deriveFormatsFromShowtimes(shows: List<DiscoveredShowtimeDTO>): List<ChildFormatDTO> {
            val seen = linkedMapOf<String, ChildFormatDTO>()
            shows.forEach { show ->
                if (show.language.isNotBlank() || show.format.isNotBlank()) {
                    val key = showtimeFormatKey(show)
                    seen.putIfAbsent(
                        key,
                        ChildFormatDTO(
                            eventCode = show.movieId,
                            language = show.language.trim(),
                            format = show.format.trim(),
                            title = show.movieTitle
                        )
                    )
                }
            }
            return seen.values.toList()
        }

        internal fun mergeShowtimesResponses(
            responses: List<ShowtimesResponse>,
            effectiveDate: String
        ): MergedShowtimesResult {
            val dedupedShows = linkedMapOf<String, DiscoveredShowtimeDTO>()
            val allDates = linkedSetOf<String>()
            val allFormats = linkedMapOf<String, ChildFormatDTO>()
            var title = ""

            responses.forEach { resp ->
                if (title.isBlank() && resp.movieTitle.isNotBlank()) {
                    title = resp.movieTitle
                }
                resp.dates.forEach { d ->
                    if (d.isNotBlank()) allDates.add(d)
                }
                resp.formats.forEach { fmt ->
                    val key = fmt.eventCode.ifBlank { "${fmt.language}|${fmt.format}" }.uppercase(Locale.US)
                    if (key.isNotBlank()) allFormats.putIfAbsent(key, fmt)
                }
                resp.showtimes.forEach { show ->
                    val key = "${show.venueCode}_${show.sessionId}"
                    dedupedShows.putIfAbsent(key, show)
                }
            }

            val sortedDates = if (allDates.isNotEmpty()) {
                allDates.sorted()
            } else if (effectiveDate.isNotBlank()) {
                listOf(effectiveDate)
            } else {
                emptyList()
            }

            val filteredShows = filterShowsByDateIfPresent(dedupedShows.values.toList(), effectiveDate)
            val finalFormats = if (allFormats.isNotEmpty()) {
                allFormats.values.toList()
            } else {
                deriveFormatsFromShowtimes(filteredShows)
            }

            return MergedShowtimesResult(
                movieTitle = title,
                dates = sortedDates,
                showtimes = filteredShows,
                formats = finalFormats
            )
        }

        internal fun retainValidFormatKey(
            selectedFormatKey: String?,
            shows: List<DiscoveredShowtimeDTO>
        ): String? {
            if (selectedFormatKey == null) return null
            return selectedFormatKey.takeIf { key -> shows.any { showtimeFormatKey(it) == key } }
        }

        internal fun resolveCityFromSlug(
            citySlug: String,
            fallbackCity: CityDTO,
            availableCities: List<CityDTO>,
            showtimes: List<DiscoveredShowtimeDTO> = emptyList()
        ): CityDTO {
            val slug = citySlug.trim()
            if (slug.isEmpty()) return fallbackCity

            availableCities.firstOrNull { it.slug.equals(slug, ignoreCase = true) }?.let { return it }

            showtimes.firstOrNull { it.citySlug.equals(slug, ignoreCase = true) }?.let { show ->
                return CityDTO(
                    id = show.cityId,
                    name = show.city.ifBlank { slug.replaceFirstChar { ch -> ch.uppercase(Locale.US) } },
                    slug = show.citySlug.ifBlank { slug },
                    regionCode = show.regionCode.ifBlank { slug.uppercase(Locale.US) }
                )
            }

            return CityDTO(
                id = 0,
                name = slug.split('-', '_').filter { it.isNotBlank() }
                    .joinToString(" ") { part -> part.replaceFirstChar { it.uppercase(Locale.US) } }
                    .ifBlank { slug },
                slug = slug,
                regionCode = slug.uppercase(Locale.US)
            )
        }

        internal fun mergeCityLists(
            existing: List<CityDTO>,
            incoming: List<CityDTO>
        ): List<CityDTO> {
            val bySlug = linkedMapOf<String, CityDTO>()
            fun mergeInto(city: CityDTO) {
                val key = city.slug.lowercase(Locale.US)
                if (key.isBlank()) return
                val prev = bySlug[key]
                bySlug[key] = if (prev == null) {
                    city
                } else {
                    prev.copy(
                        id = if (city.id > 0) city.id else prev.id,
                        name = city.name.ifBlank { prev.name },
                        regionCode = city.regionCode.ifBlank { prev.regionCode }
                    )
                }
            }
            PreviewFixtures.presetCities.forEach(::mergeInto)
            existing.forEach(::mergeInto)
            incoming.forEach(::mergeInto)
            return bySlug.values.toList()
        }

        internal fun deriveBackendLabel(backendUrl: String): String {
            val host = runCatching { URI(backendUrl.trim()).host }.getOrNull().orEmpty()
            return when {
                host.isBlank() -> "Backend"
                host.contains("myseat.duckdns.org", ignoreCase = true) -> "Oracle HYD"
                else -> host
            }
        }

        private fun formatApiError(e: Exception): String = when (e) {
            is ApiException -> if (e.statusCode > 0) "HTTP ${e.statusCode}: ${e.message}" else e.message
            else -> e.message?.takeIf { it.isNotBlank() } ?: e.javaClass.simpleName
        }

        private fun formatUptimeCompact(uptimeSec: Long): String {
            if (uptimeSec <= 0L) return "0m"
            val d = uptimeSec / 86_400L
            val h = (uptimeSec % 86_400L) / 3600L
            val m = (uptimeSec % 3600L) / 60L
            return buildString {
                if (d > 0L) append("${d}d ")
                if (h > 0L || d > 0L) append("${h}h ")
                append("${m}m")
            }
        }

        private fun AppSettings.toCityDto(): CityDTO = CityDTO(
            id = homeCityId,
            name = homeCityName,
            slug = homeCitySlug,
            regionCode = homeRegionCode
        )
    }
}
