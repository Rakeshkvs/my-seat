package com.myseat.app.ui

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Bolt
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.ErrorOutline
import androidx.compose.material.icons.filled.ExpandLess
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.filled.Link
import androidx.compose.material.icons.filled.LocationOn
import androidx.compose.material.icons.filled.Remove
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Tune
import androidx.compose.material.icons.rounded.NotificationsActive
import androidx.compose.material.icons.rounded.Star
import androidx.compose.material.icons.rounded.StarBorder
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FilterChipDefaults
import androidx.compose.material3.FilledTonalIconButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.myseat.app.model.ChildFormatDTO
import com.myseat.app.model.CinemaDTO
import com.myseat.app.model.CityDTO
import com.myseat.app.model.DiscoveredMovieDTO
import com.myseat.app.model.DiscoveredShowtimeDTO
import com.myseat.app.model.SeatRules
import com.myseat.app.ui.preview.PreviewFixtures
import com.myseat.app.ui.theme.BmsAccent
import com.myseat.app.ui.theme.DistrictAccent
import com.myseat.app.ui.theme.MySeatTheme
import com.myseat.app.ui.theme.SeatBestsellerColor
import com.myseat.app.ui.theme.StatusOpenColor
import java.time.LocalDate
import java.time.format.DateTimeFormatter
import java.util.Locale

enum class AddWatchStep {
    MOVIES,
    SHOWTIMES
}

data class AddWatchUiState(
    val isShareMode: Boolean = false,
    val sharedUrl: String = "",
    val step: AddWatchStep = AddWatchStep.MOVIES,
    val selectedCity: CityDTO = CityDTO(id = 12, name = "Hyderabad", slug = "hyderabad", regionCode = "HYD"),
    val availableCities: List<CityDTO> = PreviewFixtures.presetCities,
    val selectedProvider: String = "bms",
    val searchQuery: String = "",
    val movies: List<DiscoveredMovieDTO> = emptyList(),
    val selectedMovie: DiscoveredMovieDTO? = null,
    val selectedMovieTitle: String = "",
    val dates: List<String> = emptyList(),
    val selectedDate: String = "",
    val showtimes: List<DiscoveredShowtimeDTO> = emptyList(),
    val availableFormats: List<ChildFormatDTO> = emptyList(),
    val selectedFormatKey: String? = null,
    val selectedShowtimeKeys: Set<String> = emptySet(),
    val rules: SeatRules = SeatRules(),
    val priority: Boolean = false,
    val isLoading: Boolean = false,
    val loadingMessage: String = "",
    val isSubmitting: Boolean = false,
    val errorMessage: String = "",
    val cityCinemas: List<CinemaDTO> = emptyList(),
    val isLoadingCinemas: Boolean = false,
    val watchedTheaterCodesForCurrentMovie: Set<String> = emptySet(),
    val newShowStatusMessage: String? = null,
    val favoriteTheaters: Set<String> = emptySet()
)

internal fun normalizeTheaterFavoriteKey(venueName: String): String =
    venueName.trim().lowercase(Locale.US)

internal fun <T> sortFavoriteTheatersFirst(
    entries: List<Pair<String, T>>,
    favorites: Set<String>
): List<Pair<String, T>> {
    if (favorites.isEmpty() || entries.size <= 1) return entries
    val normalizedFavorites = favorites.mapTo(HashSet(favorites.size)) { normalizeTheaterFavoriteKey(it) }
    val (starred, unstarred) = entries.partition { normalizeTheaterFavoriteKey(it.first) in normalizedFavorites }
    return starred + unstarred
}

fun showtimeSelectionKey(show: DiscoveredShowtimeDTO): String =
    "${show.provider}|${show.venueCode}|${show.sessionId}"

fun formatComboKey(language: String, format: String): String =
    "${language.trim().uppercase(Locale.US)}|${format.trim().uppercase(Locale.US)}"

fun showtimeFormatKey(show: DiscoveredShowtimeDTO): String =
    formatComboKey(show.language, show.format)

fun formatChipLabel(language: String, format: String): String {
    val langCode = abbreviateLanguage(language)
    val fmt = normalizeFormatLabel(format)
    return when {
        langCode.isNotEmpty() && fmt.isNotEmpty() -> "$langCode · $fmt"
        langCode.isNotEmpty() -> langCode
        fmt.isNotEmpty() -> fmt
        else -> ""
    }
}

private fun normalizeFormatLabel(format: String): String {
    val trimmed = format.trim()
    if (trimmed.isEmpty()) return ""
    return trimmed
        .replace(Regex("\\b3d\\b", RegexOption.IGNORE_CASE), "3D")
        .replace(Regex("\\b2d\\b", RegexOption.IGNORE_CASE), "2D")
        .replace(Regex("\\b4dx\\b", RegexOption.IGNORE_CASE), "4DX")
        .replace(Regex("\\bimax\\b", RegexOption.IGNORE_CASE), "IMAX")
}

private fun abbreviateLanguage(language: String): String {
    val trimmed = language.trim()
    if (trimmed.isEmpty()) return ""
    return when (trimmed.lowercase(Locale.US)) {
        "english" -> "EN"
        "telugu" -> "TE"
        "hindi" -> "HI"
        "tamil" -> "TA"
        "malayalam" -> "ML"
        "kannada" -> "KN"
        "marathi" -> "MR"
        "bengali" -> "BN"
        "punjabi" -> "PA"
        "gujarati" -> "GU"
        "korean" -> "KO"
        "japanese" -> "JA"
        else -> if (trimmed.length <= 3) trimmed.uppercase(Locale.US) else trimmed
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AddWatchScreen(
    state: AddWatchUiState,
    onNavigateBack: () -> Unit,
    onBackToMovies: () -> Unit,
    onSelectCity: (CityDTO) -> Unit,
    onSelectProvider: (String) -> Unit,
    onSearchQueryChange: (String) -> Unit,
    onSelectMovie: (DiscoveredMovieDTO) -> Unit,
    onSelectDate: (String) -> Unit,
    onSelectFormat: (String?) -> Unit,
    onToggleShowtime: (DiscoveredShowtimeDTO) -> Unit,
    onClearShowtimeSelection: () -> Unit,
    onRulesChange: (SeatRules) -> Unit,
    onPriorityChange: (Boolean) -> Unit,
    onSubmitWatches: () -> Unit,
    onRetry: () -> Unit,
    onLoadDistrictCinemas: () -> Unit = {},
    onWatchTheaterForNewShows: (String, String, List<String>) -> Unit = { _, _, _ -> },
    onToggleFavoriteTheater: (String) -> Unit = {},
    modifier: Modifier = Modifier
) {
    var showCityDialog by remember { mutableStateOf(false) }
    var showWatchTheaterDialog by remember { mutableStateOf(false) }

    val topTitle = when {
        state.isShareMode && state.selectedMovieTitle.isNotBlank() -> state.selectedMovieTitle
        state.isShareMode -> "Shared Link"
        state.step == AddWatchStep.SHOWTIMES ->
            state.selectedMovie?.title ?: state.selectedMovieTitle.ifBlank { "Select Showtimes" }
        else -> "Add Watch"
    }

    Scaffold(
        modifier = modifier,
        topBar = {
            TopAppBar(
                title = {
                    Text(
                        text = topTitle,
                        fontWeight = FontWeight.Bold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                },
                navigationIcon = {
                    IconButton(
                        onClick = {
                            if (state.step == AddWatchStep.SHOWTIMES && !state.isShareMode) {
                                onBackToMovies()
                            } else {
                                onNavigateBack()
                            }
                        }
                    ) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.ArrowBack,
                            contentDescription = "Back"
                        )
                    }
                },
                actions = {
                    if (!state.isShareMode) {
                        Surface(
                            onClick = { showCityDialog = true },
                            shape = RoundedCornerShape(10.dp),
                            color = MaterialTheme.colorScheme.surfaceContainerHigh,
                            modifier = Modifier.padding(end = 12.dp)
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Filled.LocationOn,
                                    contentDescription = "City",
                                    tint = MaterialTheme.colorScheme.primary,
                                    modifier = Modifier.size(16.dp)
                                )
                                Text(
                                    text = state.selectedCity.name,
                                    style = MaterialTheme.typography.labelMedium,
                                    fontWeight = FontWeight.SemiBold
                                )
                            }
                        }
                    }
                },
                colors = TopAppBarDefaults.topAppBarColors(
                    containerColor = MaterialTheme.colorScheme.surface
                )
            )
        },
        bottomBar = {
            if (state.step == AddWatchStep.SHOWTIMES && state.selectedShowtimeKeys.isNotEmpty()) {
                StickySelectionBottomBar(
                    selectedCount = state.selectedShowtimeKeys.size,
                    showPriorityOption = state.selectedProvider.equals("bms", ignoreCase = true) ||
                        state.showtimes.any { it.provider.equals("bms", ignoreCase = true) },
                    rules = state.rules,
                    priority = state.priority,
                    isSubmitting = state.isSubmitting,
                    onRulesChange = onRulesChange,
                    onPriorityChange = onPriorityChange,
                    onClearSelection = onClearShowtimeSelection,
                    onSubmitWatches = onSubmitWatches
                )
            }
        }
    ) { innerPadding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding)
        ) {
            if (state.isShareMode && state.sharedUrl.isNotBlank()) {
                Surface(
                    color = MaterialTheme.colorScheme.surfaceContainer,
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 8.dp),
                    shape = RoundedCornerShape(12.dp)
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Filled.Link,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.primary,
                            modifier = Modifier.size(16.dp)
                        )
                        Text(
                            text = state.sharedUrl,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
            } else if (state.step == AddWatchStep.MOVIES) {
                ProviderSegmentedToggle(
                    selectedProvider = state.selectedProvider,
                    onSelectProvider = onSelectProvider,
                    modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp)
                )
            }

            if (state.isLoading) {
                LoadingBanner(
                    message = state.loadingMessage.ifBlank {
                        if (state.selectedProvider.equals("bms", ignoreCase = true)) {
                            "Loading BookMyShow via device..."
                        } else {
                            "Loading District catalog..."
                        }
                    }
                )
            }

            if (state.errorMessage.isNotBlank()) {
                ErrorRetryCard(
                    message = state.errorMessage,
                    onRetry = onRetry,
                    modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp)
                )
            }

            when (state.step) {
                AddWatchStep.MOVIES -> {
                    MovieBrowseStep(
                        movies = state.movies,
                        searchQuery = state.searchQuery,
                        isLoading = state.isLoading,
                        onSearchQueryChange = onSearchQueryChange,
                        onSelectMovie = onSelectMovie
                    )
                }
                AddWatchStep.SHOWTIMES -> {
                    ShowtimesPickerStep(
                        provider = state.selectedProvider,
                        dates = state.dates,
                        selectedDate = state.selectedDate,
                        showtimes = state.showtimes,
                        selectedFormatKey = state.selectedFormatKey,
                        selectedKeys = state.selectedShowtimeKeys,
                        isLoading = state.isLoading,
                        watchedTheaterCodes = state.watchedTheaterCodesForCurrentMovie,
                        newShowStatusMessage = state.newShowStatusMessage,
                        favoriteTheaters = state.favoriteTheaters,
                        onSelectDate = onSelectDate,
                        onSelectFormat = onSelectFormat,
                        onToggleShowtime = onToggleShowtime,
                        onOpenWatchTheaterDialog = {
                            onLoadDistrictCinemas()
                            showWatchTheaterDialog = true
                        },
                        onWatchTheaterForNewShows = onWatchTheaterForNewShows,
                        onToggleFavoriteTheater = onToggleFavoriteTheater
                    )
                }
            }
        }
    }

    if (showCityDialog) {
        CityPickerDialog(
            selectedCity = state.selectedCity,
            cities = state.availableCities,
            onSelectCity = {
                onSelectCity(it)
                showCityDialog = false
            },
            onDismiss = { showCityDialog = false }
        )
    }

    if (showWatchTheaterDialog) {
        WatchTheaterDialog(
            cityName = state.selectedCity.name,
            cinemas = state.cityCinemas,
            isLoading = state.isLoadingCinemas,
            watchedTheaterCodes = state.watchedTheaterCodesForCurrentMovie,
            favoriteTheaters = state.favoriteTheaters,
            onToggleFavoriteTheater = onToggleFavoriteTheater,
            onSelectTheater = { venueCode, venueName ->
                val knownSessionIds = if (venueCode == "*") {
                    state.showtimes.map { it.sessionId }.filter { it.isNotBlank() }
                } else {
                    state.showtimes
                        .filter { it.venueCode == venueCode }
                        .map { it.sessionId }
                        .filter { it.isNotBlank() }
                }
                onWatchTheaterForNewShows(venueCode, venueName, knownSessionIds)
                showWatchTheaterDialog = false
            },
            onDismiss = { showWatchTheaterDialog = false }
        )
    }
}

@Composable
private fun ProviderSegmentedToggle(
    selectedProvider: String,
    onSelectProvider: (String) -> Unit,
    modifier: Modifier = Modifier
) {
    val options = listOf("bms" to "BookMyShow", "district" to "District")
    SingleChoiceSegmentedButtonRow(modifier = modifier.fillMaxWidth()) {
        options.forEachIndexed { index, (key, label) ->
            val selected = selectedProvider.equals(key, ignoreCase = true)
            val accent = if (key == "bms") BmsAccent else DistrictAccent
            SegmentedButton(
                selected = selected,
                onClick = { onSelectProvider(key) },
                shape = SegmentedButtonDefaults.itemShape(index = index, count = options.size),
                colors = SegmentedButtonDefaults.colors(
                    activeContainerColor = accent.copy(alpha = 0.20f),
                    activeContentColor = accent
                )
            ) {
                Text(label, fontWeight = FontWeight.SemiBold)
            }
        }
    }
}

@Composable
private fun LoadingBanner(message: String) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        CircularProgressIndicator(modifier = Modifier.size(20.dp), strokeWidth = 2.dp)
        Text(
            text = message,
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant
        )
    }
}

@Composable
private fun ErrorRetryCard(
    message: String,
    onRetry: () -> Unit,
    modifier: Modifier = Modifier
) {
    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(12.dp),
        color = MaterialTheme.colorScheme.errorContainer.copy(alpha = 0.7f),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.error.copy(alpha = 0.4f))
    ) {
        Row(
            modifier = Modifier.padding(12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            Icon(
                imageVector = Icons.Filled.ErrorOutline,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.error
            )
            Text(
                text = message,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onErrorContainer,
                modifier = Modifier.weight(1f)
            )
            TextButton(onClick = onRetry) {
                Text("Retry")
            }
        }
    }
}

@Composable
private fun MovieBrowseStep(
    movies: List<DiscoveredMovieDTO>,
    searchQuery: String,
    isLoading: Boolean,
    onSearchQueryChange: (String) -> Unit,
    onSelectMovie: (DiscoveredMovieDTO) -> Unit
) {
    val filteredMovies = remember(movies, searchQuery) {
        val q = searchQuery.trim()
        if (q.isEmpty()) movies
        else movies.filter {
            it.title.contains(q, ignoreCase = true) ||
                it.language.contains(q, ignoreCase = true) ||
                it.genre.contains(q, ignoreCase = true)
        }
    }

    Column(modifier = Modifier.fillMaxSize()) {
        OutlinedTextField(
            value = searchQuery,
            onValueChange = onSearchQueryChange,
            placeholder = { Text("Search movies by title or language") },
            leadingIcon = { Icon(Icons.Filled.Search, contentDescription = null) },
            trailingIcon = {
                if (searchQuery.isNotEmpty()) {
                    IconButton(onClick = { onSearchQueryChange("") }) {
                        Icon(Icons.Filled.Close, contentDescription = "Clear search")
                    }
                }
            },
            singleLine = true,
            shape = RoundedCornerShape(14.dp),
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 6.dp)
        )

        if (!isLoading && filteredMovies.isEmpty()) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(32.dp),
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = if (movies.isEmpty()) "No movies loaded for this city yet."
                    else "No movies match \"$searchQuery\".",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }
        } else {
            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(16.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                itemsIndexed(
                    filteredMovies,
                    key = { idx, it -> "${it.provider}_${it.movieId}_${it.language}_${it.format}_$idx" }
                ) { _, movie ->
                    MovieCardItem(
                        movie = movie,
                        onClick = { onSelectMovie(movie) }
                    )
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun MovieCardItem(
    movie: DiscoveredMovieDTO,
    onClick: () -> Unit
) {
    Card(
        shape = RoundedCornerShape(14.dp),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick)
    ) {
        Row(
            modifier = Modifier.padding(14.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            Column(
                modifier = Modifier.weight(1f),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    ProviderChip(provider = movie.provider)
                    Text(
                        text = movie.title,
                        style = MaterialTheme.typography.titleMedium,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    if (movie.language.isNotBlank()) InfoPill(movie.language)
                    if (movie.format.isNotBlank()) InfoPill(movie.format)
                    if (movie.genre.isNotBlank()) InfoPill(movie.genre)
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ShowtimesPickerStep(
    provider: String,
    dates: List<String>,
    selectedDate: String,
    showtimes: List<DiscoveredShowtimeDTO>,
    selectedFormatKey: String?,
    selectedKeys: Set<String>,
    isLoading: Boolean,
    watchedTheaterCodes: Set<String>,
    newShowStatusMessage: String?,
    favoriteTheaters: Set<String>,
    onSelectDate: (String) -> Unit,
    onSelectFormat: (String?) -> Unit,
    onToggleShowtime: (DiscoveredShowtimeDTO) -> Unit,
    onOpenWatchTheaterDialog: () -> Unit,
    onWatchTheaterForNewShows: (String, String, List<String>) -> Unit,
    onToggleFavoriteTheater: (String) -> Unit
) {
    val isDistrict = provider.equals("district", ignoreCase = true)
    val uniqueDates = remember(dates) { dates.distinct() }
    val formatOptions = remember(showtimes) {
        showtimes
            .filter { it.language.isNotBlank() || it.format.isNotBlank() }
            .distinctBy { showtimeFormatKey(it) }
            .map { showtimeFormatKey(it) to formatChipLabel(it.language, it.format) }
    }
    val hasMultipleFormats = formatOptions.size > 1
    val effectiveSelectedFormatKey = if (hasMultipleFormats && formatOptions.any { it.first == selectedFormatKey }) {
        selectedFormatKey
    } else {
        null
    }
    val displayedShowtimes = remember(showtimes, effectiveSelectedFormatKey) {
        if (effectiveSelectedFormatKey == null) showtimes
        else showtimes.filter { showtimeFormatKey(it) == effectiveSelectedFormatKey }
    }
    val sortedTheaterEntries = remember(displayedShowtimes, favoriteTheaters) {
        val grouped = displayedShowtimes.groupBy { it.venueName.ifBlank { it.venueCode } }
        sortFavoriteTheatersFirst(grouped.entries.map { it.key to it.value }, favoriteTheaters)
    }

    Column(modifier = Modifier.fillMaxSize()) {
        if (uniqueDates.isNotEmpty()) {
            LazyRow(
                contentPadding = PaddingValues(horizontal = 16.dp, vertical = 4.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                items(uniqueDates, key = { it }) { date ->
                    val isSelected = date == selectedDate
                    FilterChip(
                        selected = isSelected,
                        onClick = { onSelectDate(date) },
                        label = {
                            Text(
                                text = formatDateChip(date),
                                fontWeight = if (isSelected) FontWeight.Bold else FontWeight.Medium
                            )
                        }
                    )
                }
            }
        }

        if (hasMultipleFormats) {
            LazyRow(
                contentPadding = PaddingValues(horizontal = 16.dp, vertical = 2.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                item(key = "format_all") {
                    val isSelected = effectiveSelectedFormatKey == null
                    FilterChip(
                        selected = isSelected,
                        onClick = { onSelectFormat(null) },
                        label = {
                            Text(
                                text = "All",
                                fontWeight = if (isSelected) FontWeight.Bold else FontWeight.Medium
                            )
                        }
                    )
                }
                items(formatOptions, key = { it.first }) { (key, label) ->
                    val isSelected = key == effectiveSelectedFormatKey
                    FilterChip(
                        selected = isSelected,
                        onClick = { onSelectFormat(if (isSelected) null else key) },
                        label = {
                            Text(
                                text = label,
                                fontWeight = if (isSelected) FontWeight.Bold else FontWeight.Medium
                            )
                        }
                    )
                }
            }
        }

        if (isDistrict) {
            Surface(
                onClick = onOpenWatchTheaterDialog,
                shape = RoundedCornerShape(12.dp),
                color = DistrictAccent.copy(alpha = 0.14f),
                border = BorderStroke(1.dp, DistrictAccent.copy(alpha = 0.40f)),
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 4.dp)
            ) {
                Row(
                    modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    Icon(
                        imageVector = Icons.Rounded.NotificationsActive,
                        contentDescription = null,
                        tint = DistrictAccent,
                        modifier = Modifier.size(18.dp)
                    )
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = "Watch a theater for new shows",
                            style = MaterialTheme.typography.labelLarge,
                            fontWeight = FontWeight.SemiBold,
                            color = MaterialTheme.colorScheme.onSurface
                        )
                        val dateLabel = selectedDate.takeIf { it.isNotBlank() }?.let { formatDateChip(it) } ?: "this date"
                        Text(
                            text = "Alert when a theater adds a new show on $dateLabel",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                }
            }
            if (!newShowStatusMessage.isNullOrBlank()) {
                Surface(
                    shape = RoundedCornerShape(10.dp),
                    color = StatusOpenColor.copy(alpha = 0.14f),
                    border = BorderStroke(1.dp, StatusOpenColor.copy(alpha = 0.4f)),
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 2.dp)
                ) {
                    Text(
                        text = newShowStatusMessage,
                        style = MaterialTheme.typography.labelMedium,
                        fontWeight = FontWeight.SemiBold,
                        color = StatusOpenColor,
                        modifier = Modifier.padding(horizontal = 12.dp, vertical = 6.dp)
                    )
                }
            }
        }

        if (!isLoading && sortedTheaterEntries.isEmpty()) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(32.dp),
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = "No showtimes found for this date.",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }
        } else {
            LazyColumn(
                modifier = Modifier
                    .weight(1f)
                    .fillMaxWidth(),
                contentPadding = PaddingValues(
                    start = 16.dp,
                    end = 16.dp,
                    top = 6.dp,
                    bottom = 24.dp
                ),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                sortedTheaterEntries.forEach { (theaterName, shows) ->
                    item(key = theaterName) {
                        val firstShow = shows.first()
                        val venueCode = firstShow.venueCode.ifBlank { theaterName }
                        val isWatchingNewShows = venueCode in watchedTheaterCodes
                        val isStarred = normalizeTheaterFavoriteKey(theaterName) in favoriteTheaters
                        TheaterShowtimesCard(
                            theaterName = theaterName,
                            venueCode = venueCode,
                            shows = shows,
                            selectedKeys = selectedKeys,
                            isWatchingNewShows = isWatchingNewShows,
                            isStarred = isStarred,
                            onToggleShowtime = onToggleShowtime,
                            onWatchTheaterForNewShows = onWatchTheaterForNewShows,
                            onToggleFavoriteTheater = onToggleFavoriteTheater
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun TheaterShowtimesCard(
    theaterName: String,
    venueCode: String,
    shows: List<DiscoveredShowtimeDTO>,
    selectedKeys: Set<String>,
    isWatchingNewShows: Boolean,
    isStarred: Boolean,
    onToggleShowtime: (DiscoveredShowtimeDTO) -> Unit,
    onWatchTheaterForNewShows: (String, String, List<String>) -> Unit,
    onToggleFavoriteTheater: (String) -> Unit
) {
    val firstShow = shows.first()
    val groupedByFormat = remember(shows) {
        shows
            .groupBy { formatChipLabel(it.language, it.format) }
            .map { (label, groupShows) ->
                label to groupShows.sortedWith(compareBy<DiscoveredShowtimeDTO> { it.showTimeMs }.thenBy { it.sessionId })
            }
    }

    Card(
        shape = RoundedCornerShape(14.dp),
        colors = CardDefaults.cardColors(
            containerColor = MaterialTheme.colorScheme.surfaceContainer
        ),
        border = BorderStroke(
            1.dp,
            if (isStarred) SeatBestsellerColor.copy(alpha = 0.55f)
            else MaterialTheme.colorScheme.outlineVariant
        ),
        modifier = Modifier.fillMaxWidth()
    ) {
        Column(
            modifier = Modifier.padding(horizontal = 12.dp, vertical = 10.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                ProviderChip(provider = firstShow.provider)
                Text(
                    text = theaterName,
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.Bold,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f)
                )
                IconButton(
                    onClick = { onToggleFavoriteTheater(theaterName) },
                    modifier = Modifier.size(32.dp)
                ) {
                    Icon(
                        imageVector = if (isStarred) Icons.Rounded.Star else Icons.Rounded.StarBorder,
                        contentDescription = if (isStarred) "Unstar theater" else "Star theater",
                        tint = if (isStarred) SeatBestsellerColor else MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.size(20.dp)
                    )
                }
                if (firstShow.provider.equals("district", ignoreCase = true)) {
                    Surface(
                        onClick = {
                            if (!isWatchingNewShows) {
                                onWatchTheaterForNewShows(
                                    venueCode,
                                    theaterName,
                                    shows.map { it.sessionId }.filter { it.isNotBlank() }
                                )
                            }
                        },
                        shape = RoundedCornerShape(8.dp),
                        color = if (isWatchingNewShows) {
                            StatusOpenColor.copy(alpha = 0.16f)
                        } else {
                            DistrictAccent.copy(alpha = 0.16f)
                        },
                        border = BorderStroke(
                            1.dp,
                            if (isWatchingNewShows) StatusOpenColor.copy(alpha = 0.45f)
                            else DistrictAccent.copy(alpha = 0.45f)
                        )
                    ) {
                        Text(
                            text = if (isWatchingNewShows) "Watching ✓" else "+ New Shows",
                            style = MaterialTheme.typography.labelSmall,
                            fontWeight = FontWeight.SemiBold,
                            color = if (isWatchingNewShows) StatusOpenColor else DistrictAccent,
                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp)
                        )
                    }
                }
            }

            groupedByFormat.forEachIndexed { groupIdx, (formatLabel, formatShows) ->
                if (groupIdx > 0) {
                    HorizontalDivider(
                        color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f),
                        thickness = 0.5.dp
                    )
                }
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    if (formatLabel.isNotBlank()) {
                        Text(
                            text = formatLabel,
                            style = MaterialTheme.typography.labelSmall,
                            fontWeight = FontWeight.SemiBold,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                    formatShows.chunked(3).forEach { rowShows ->
                        val rowHasNote = rowShows.any { it.screenNote.isNotBlank() }
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            rowShows.forEach { show ->
                                val selected = showtimeSelectionKey(show) in selectedKeys
                                ShowtimeGridTile(
                                    timeText = show.showTimeIst,
                                    noteText = show.screenNote,
                                    tall = rowHasNote,
                                    selected = selected,
                                    onClick = { onToggleShowtime(show) },
                                    modifier = Modifier.weight(1f)
                                )
                            }
                            repeat(3 - rowShows.size) {
                                Spacer(modifier = Modifier.weight(1f))
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun ShowtimeGridTile(
    timeText: String,
    noteText: String,
    tall: Boolean,
    selected: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    Surface(
        onClick = onClick,
        shape = RoundedCornerShape(10.dp),
        color = if (selected) {
            MaterialTheme.colorScheme.secondaryContainer
        } else {
            MaterialTheme.colorScheme.surfaceContainerHigh.copy(alpha = 0.55f)
        },
        border = BorderStroke(
            width = if (selected) 1.5.dp else 1.dp,
            color = if (selected) {
                StatusOpenColor
            } else {
                MaterialTheme.colorScheme.outlineVariant
            }
        ),
        modifier = modifier.height(if (tall) 48.dp else 38.dp)
    ) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(horizontal = 6.dp, vertical = 3.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.Center
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.Center
            ) {
                if (selected) {
                    Icon(
                        imageVector = Icons.Filled.Check,
                        contentDescription = "Selected",
                        tint = MaterialTheme.colorScheme.onSecondaryContainer,
                        modifier = Modifier.size(13.dp)
                    )
                    Spacer(modifier = Modifier.width(3.dp))
                }
                Text(
                    text = timeText,
                    style = MaterialTheme.typography.labelMedium,
                    fontWeight = if (selected) FontWeight.Bold else FontWeight.SemiBold,
                    color = if (selected) {
                        MaterialTheme.colorScheme.onSecondaryContainer
                    } else {
                        MaterialTheme.colorScheme.onSurface
                    },
                    maxLines = 1,
                    softWrap = false
                )
            }
            if (noteText.isNotBlank()) {
                Text(
                    text = noteText,
                    fontSize = 9.sp,
                    lineHeight = 11.sp,
                    fontWeight = FontWeight.Medium,
                    color = if (selected) {
                        MaterialTheme.colorScheme.onSecondaryContainer.copy(alpha = 0.85f)
                    } else {
                        MaterialTheme.colorScheme.onSurfaceVariant
                    },
                    textAlign = TextAlign.Center,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }
    }
}

@Composable
private fun StickySelectionBottomBar(
    selectedCount: Int,
    showPriorityOption: Boolean,
    rules: SeatRules,
    priority: Boolean,
    isSubmitting: Boolean,
    onRulesChange: (SeatRules) -> Unit,
    onPriorityChange: (Boolean) -> Unit,
    onClearSelection: () -> Unit,
    onSubmitWatches: () -> Unit
) {
    var rulesExpanded by remember { mutableStateOf(false) }

    Surface(
        tonalElevation = 6.dp,
        shadowElevation = 10.dp,
        color = MaterialTheme.colorScheme.surfaceContainerHigh,
        modifier = Modifier.fillMaxWidth()
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .padding(horizontal = 16.dp, vertical = 12.dp)
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clickable { rulesExpanded = !rulesExpanded }
                    .padding(bottom = 8.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Icon(
                    imageVector = Icons.Filled.Tune,
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.primary,
                    modifier = Modifier.size(18.dp)
                )
                Spacer(modifier = Modifier.width(8.dp))
                Text(
                    text = buildString {
                        append("Rules: ")
                        append(formatRulesPill(rules))
                        if (priority && showPriorityOption) append(" · Priority")
                    },
                    style = MaterialTheme.typography.bodySmall,
                    fontWeight = FontWeight.Medium,
                    modifier = Modifier.weight(1f)
                )
                Icon(
                    imageVector = if (rulesExpanded) Icons.Filled.ExpandLess else Icons.Filled.ExpandMore,
                    contentDescription = "Toggle rule overrides"
                )
            }

            AnimatedVisibility(visible = rulesExpanded) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                    modifier = Modifier.padding(bottom = 10.dp)
                ) {
                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                    StepperRow(
                        label = "Min adjacent seats",
                        value = rules.minAdjacent,
                        range = 1..6,
                        onValueChange = { onRulesChange(rules.copy(minAdjacent = it)) }
                    )
                    StepperRow(
                        label = "Skip front rows",
                        value = rules.skipFrontRows,
                        range = 0..10,
                        onValueChange = { onRulesChange(rules.copy(skipFrontRows = it)) }
                    )
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Text(
                            text = "Bestseller seats only ★",
                            style = MaterialTheme.typography.bodyMedium,
                            modifier = Modifier.weight(1f)
                        )
                        Switch(
                            checked = rules.bestsellerOnly,
                            onCheckedChange = { onRulesChange(rules.copy(bestsellerOnly = it)) }
                        )
                    }
                    if (showPriorityOption) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Row(
                                modifier = Modifier.weight(1f),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Filled.Bolt,
                                    contentDescription = null,
                                    tint = SeatBestsellerColor,
                                    modifier = Modifier.size(18.dp)
                                )
                                Text(
                                    text = "BMS Priority fast-lane",
                                    style = MaterialTheme.typography.bodyMedium
                                )
                            }
                            Switch(
                                checked = priority,
                                onCheckedChange = onPriorityChange
                            )
                        }
                    }
                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                }
            }

            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                TextButton(
                    onClick = onClearSelection,
                    enabled = !isSubmitting
                ) {
                    Text("Clear")
                }
                Button(
                    onClick = onSubmitWatches,
                    enabled = !isSubmitting,
                    modifier = Modifier.weight(1f),
                    shape = RoundedCornerShape(12.dp)
                ) {
                    if (isSubmitting) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(18.dp),
                            strokeWidth = 2.dp,
                            color = MaterialTheme.colorScheme.onPrimary
                        )
                        Spacer(modifier = Modifier.width(8.dp))
                    }
                    Text(
                        text = if (selectedCount == 1) "Watch 1 show" else "Watch $selectedCount shows",
                        fontWeight = FontWeight.Bold
                    )
                }
            }
        }
    }
}

@Composable
internal fun StepperRow(
    label: String,
    value: Int,
    range: IntRange,
    onValueChange: (Int) -> Unit,
    modifier: Modifier = Modifier
) {
    Row(
        modifier = modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.bodyMedium,
            modifier = Modifier.weight(1f)
        )
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            FilledTonalIconButton(
                onClick = { if (value > range.first) onValueChange(value - 1) },
                enabled = value > range.first,
                modifier = Modifier.size(32.dp)
            ) {
                Icon(
                    imageVector = Icons.Filled.Remove,
                    contentDescription = "Decrease $label",
                    modifier = Modifier.size(16.dp)
                )
            }
            Text(
                text = value.toString(),
                style = MaterialTheme.typography.titleSmall,
                fontWeight = FontWeight.Bold,
                modifier = Modifier.width(24.dp),
                textAlign = androidx.compose.ui.text.style.TextAlign.Center
            )
            FilledTonalIconButton(
                onClick = { if (value < range.last) onValueChange(value + 1) },
                enabled = value < range.last,
                modifier = Modifier.size(32.dp)
            ) {
                Icon(
                    imageVector = Icons.Filled.Add,
                    contentDescription = "Increase $label",
                    modifier = Modifier.size(16.dp)
                )
            }
        }
    }
}

internal fun filterPickerCities(
    cities: List<CityDTO>,
    selectedCity: CityDTO,
    query: String
): List<CityDTO> {
    val unique = (cities + listOf(selectedCity))
        .filter { it.slug.isNotBlank() }
        .distinctBy { it.slug.lowercase(Locale.US) }
    val q = query.trim()
    if (q.isEmpty()) {
        val primarySlugs = PreviewFixtures.presetCities
            .mapTo(linkedSetOf()) { it.slug.lowercase(Locale.US) }
        if (selectedCity.slug.isNotBlank()) {
            primarySlugs.add(selectedCity.slug.lowercase(Locale.US))
        }
        return unique.filter { it.slug.lowercase(Locale.US) in primarySlugs }
    }
    return unique.filter {
        it.name.contains(q, ignoreCase = true) ||
            it.regionCode.contains(q, ignoreCase = true) ||
            it.slug.contains(q, ignoreCase = true)
    }
}

@Composable
private fun CityPickerDialog(
    selectedCity: CityDTO,
    cities: List<CityDTO>,
    onSelectCity: (CityDTO) -> Unit,
    onDismiss: () -> Unit
) {
    var query by remember { mutableStateOf("") }
    val filteredCities = remember(cities, selectedCity, query) {
        filterPickerCities(cities = cities, selectedCity = selectedCity, query = query)
    }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("Select City") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(
                    value = query,
                    onValueChange = { query = it },
                    placeholder = { Text("Search city...") },
                    leadingIcon = { Icon(Icons.Filled.Search, contentDescription = null) },
                    trailingIcon = {
                        if (query.isNotEmpty()) {
                            IconButton(onClick = { query = "" }) {
                                Icon(Icons.Filled.Close, contentDescription = "Clear city search")
                            }
                        }
                    },
                    singleLine = true,
                    shape = RoundedCornerShape(12.dp),
                    modifier = Modifier.fillMaxWidth()
                )
                if (filteredCities.isEmpty()) {
                    Text(
                        text = "No cities match \"$query\"",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(vertical = 12.dp)
                    )
                } else {
                    LazyColumn(
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(max = 360.dp),
                        verticalArrangement = Arrangement.spacedBy(2.dp)
                    ) {
                        items(filteredCities, key = { it.slug.lowercase(Locale.US) }) { city ->
                            val selected = city.slug.equals(selectedCity.slug, ignoreCase = true)
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable { onSelectCity(city) }
                                    .padding(vertical = 8.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                RadioButton(
                                    selected = selected,
                                    onClick = { onSelectCity(city) }
                                )
                                Spacer(modifier = Modifier.width(8.dp))
                                Column {
                                    Text(
                                        text = city.name,
                                        style = MaterialTheme.typography.bodyLarge,
                                        fontWeight = if (selected) FontWeight.Bold else FontWeight.Normal
                                    )
                                    Text(
                                        text = "${city.regionCode.ifBlank { city.slug.uppercase(Locale.US) }} · ID ${city.id}",
                                        style = MaterialTheme.typography.labelSmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant
                                    )
                                }
                            }
                        }
                    }
                }
            }
        },
        confirmButton = {
            TextButton(onClick = onDismiss) {
                Text("Close")
            }
        }
    )
}

@Composable
private fun WatchTheaterDialog(
    cityName: String,
    cinemas: List<CinemaDTO>,
    isLoading: Boolean,
    watchedTheaterCodes: Set<String>,
    favoriteTheaters: Set<String>,
    onToggleFavoriteTheater: (String) -> Unit = {},
    onSelectTheater: (venueCode: String, venueName: String) -> Unit,
    onDismiss: () -> Unit
) {
    var query by remember { mutableStateOf("") }
    val filteredCinemas = remember(cinemas, query, favoriteTheaters) {
        val q = query.trim()
        val matching = if (q.isEmpty()) cinemas
        else cinemas.filter {
            it.name.contains(q, ignoreCase = true) ||
                it.address.contains(q, ignoreCase = true)
        }
        sortFavoriteTheatersFirst(matching.map { it.name to it }, favoriteTheaters).map { it.second }
    }
    val showAnyTheater = remember(query) {
        val q = query.trim()
        q.isEmpty() || "Any Theater".contains(q, ignoreCase = true)
    }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("Watch Theater · $cityName") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(
                    value = query,
                    onValueChange = { query = it },
                    placeholder = { Text("Search theater...") },
                    leadingIcon = { Icon(Icons.Filled.Search, contentDescription = null) },
                    trailingIcon = {
                        if (query.isNotEmpty()) {
                            IconButton(onClick = { query = "" }) {
                                Icon(Icons.Filled.Close, contentDescription = "Clear search")
                            }
                        }
                    },
                    singleLine = true,
                    shape = RoundedCornerShape(12.dp),
                    modifier = Modifier.fillMaxWidth()
                )
                if (isLoading && cinemas.isEmpty()) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(vertical = 12.dp),
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        CircularProgressIndicator(modifier = Modifier.size(18.dp), strokeWidth = 2.dp)
                        Text(
                            text = "Loading District theaters...",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                }
                LazyColumn(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = 360.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    if (showAnyTheater) {
                        item(key = "any_theater") {
                            val isWatched = "*" in watchedTheaterCodes
                            Surface(
                                onClick = {
                                    if (!isWatched) onSelectTheater("*", "Any Theater")
                                },
                                shape = RoundedCornerShape(10.dp),
                                color = DistrictAccent.copy(alpha = 0.10f),
                                modifier = Modifier.fillMaxWidth()
                            ) {
                                Row(
                                    modifier = Modifier.padding(horizontal = 10.dp, vertical = 10.dp),
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(
                                            text = "Any Theater",
                                            style = MaterialTheme.typography.bodyMedium,
                                            fontWeight = FontWeight.Bold
                                        )
                                        Text(
                                            text = "Alert when any theater in $cityName adds a new show",
                                            style = MaterialTheme.typography.labelSmall,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant
                                        )
                                    }
                                    if (isWatched) {
                                        Text(
                                            text = "Watching ✓",
                                            style = MaterialTheme.typography.labelSmall,
                                            fontWeight = FontWeight.SemiBold,
                                            color = StatusOpenColor
                                        )
                                    }
                                }
                            }
                        }
                    }
                    items(filteredCinemas, key = { it.id.ifBlank { it.name } }) { cinema ->
                        val isWatched = cinema.id in watchedTheaterCodes
                        val isStarred = normalizeTheaterFavoriteKey(cinema.name) in favoriteTheaters
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable(enabled = !isWatched) {
                                    onSelectTheater(cinema.id, cinema.name)
                                }
                                .padding(horizontal = 6.dp, vertical = 8.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                                ) {
                                    if (isStarred) {
                                        Icon(
                                            imageVector = Icons.Rounded.Star,
                                            contentDescription = null,
                                            tint = SeatBestsellerColor,
                                            modifier = Modifier.size(16.dp)
                                        )
                                    }
                                    Text(
                                        text = cinema.name,
                                        style = MaterialTheme.typography.bodyMedium,
                                        fontWeight = FontWeight.SemiBold,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                                if (cinema.address.isNotBlank()) {
                                    Text(
                                        text = cinema.address,
                                        style = MaterialTheme.typography.labelSmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            }
                            IconButton(
                                onClick = { onToggleFavoriteTheater(cinema.name) },
                                modifier = Modifier.size(28.dp)
                            ) {
                                Icon(
                                    imageVector = if (isStarred) Icons.Rounded.Star else Icons.Rounded.StarBorder,
                                    contentDescription = if (isStarred) "Unstar theater" else "Star theater",
                                    tint = if (isStarred) SeatBestsellerColor else MaterialTheme.colorScheme.onSurfaceVariant,
                                    modifier = Modifier.size(18.dp)
                                )
                            }
                            if (isWatched) {
                                Spacer(modifier = Modifier.width(6.dp))
                                Text(
                                    text = "Watching ✓",
                                    style = MaterialTheme.typography.labelSmall,
                                    fontWeight = FontWeight.SemiBold,
                                    color = StatusOpenColor
                                )
                            }
                        }
                    }
                }
            }
        },
        confirmButton = {
            TextButton(onClick = onDismiss) {
                Text("Close")
            }
        }
    )
}

private val isoDateFormat = DateTimeFormatter.ofPattern("yyyy-MM-dd", Locale.US)
private val compactDateFormat = DateTimeFormatter.ofPattern("yyyyMMdd", Locale.US)
private val chipDateFormat = DateTimeFormatter.ofPattern("dd MMM", Locale.US)

internal fun formatDateChip(date: String): String {
    return runCatching {
        val parsed = when {
            date.contains('-') -> LocalDate.parse(date, isoDateFormat)
            date.length == 8 && date.all { it.isDigit() } -> LocalDate.parse(date, compactDateFormat)
            else -> return date
        }
        parsed.format(chipDateFormat)
    }.getOrDefault(date)
}

@Preview(showBackground = true)
@Composable
private fun AddWatchMovieBrowsePreview() {
    MySeatTheme {
        AddWatchScreen(
            state = AddWatchUiState(
                step = AddWatchStep.MOVIES,
                selectedProvider = "bms",
                movies = PreviewFixtures.sampleMovies
            ),
            onNavigateBack = {},
            onBackToMovies = {},
            onSelectCity = {},
            onSelectProvider = {},
            onSearchQueryChange = {},
            onSelectMovie = {},
            onSelectDate = {},
            onSelectFormat = {},
            onToggleShowtime = {},
            onClearShowtimeSelection = {},
            onRulesChange = {},
            onPriorityChange = {},
            onSubmitWatches = {},
            onRetry = {}
        )
    }
}

@Preview(showBackground = true)
@Composable
private fun AddWatchShowtimesMultiSelectPreview() {
    MySeatTheme {
        val shows = PreviewFixtures.sampleShowtimes
        AddWatchScreen(
            state = AddWatchUiState(
                step = AddWatchStep.SHOWTIMES,
                selectedProvider = "bms",
                selectedMovie = PreviewFixtures.sampleMovies.first(),
                dates = listOf("2026-11-28", "2026-11-29", "2026-11-30"),
                selectedDate = "2026-11-28",
                showtimes = shows,
                selectedShowtimeKeys = setOf(
                    showtimeSelectionKey(shows[0]),
                    showtimeSelectionKey(shows[2])
                ),
                rules = SeatRules(minAdjacent = 2, skipFrontRows = 2, bestsellerOnly = false),
                priority = true
            ),
            onNavigateBack = {},
            onBackToMovies = {},
            onSelectCity = {},
            onSelectProvider = {},
            onSearchQueryChange = {},
            onSelectMovie = {},
            onSelectDate = {},
            onSelectFormat = {},
            onToggleShowtime = {},
            onClearShowtimeSelection = {},
            onRulesChange = {},
            onPriorityChange = {},
            onSubmitWatches = {},
            onRetry = {}
        )
    }
}
