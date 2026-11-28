package com.myseat.app

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.ui.Modifier
import androidx.lifecycle.lifecycleScope
import com.google.firebase.messaging.FirebaseMessaging
import com.myseat.app.data.BackendApiClient
import com.myseat.app.data.BmsWebViewRelay
import com.myseat.app.data.SettingsStore
import com.myseat.app.fcm.HandoffRouter
import com.myseat.app.fcm.SeatMessagingService
import com.myseat.app.ui.AddWatchScreen
import com.myseat.app.ui.HomeScreen
import com.myseat.app.ui.SeatMapDetailScreen
import com.myseat.app.ui.SettingsScreen
import com.myseat.app.ui.theme.MySeatTheme

class MainActivity : ComponentActivity() {

    private lateinit var settingsStore: SettingsStore
    private lateinit var bmsRelay: BmsWebViewRelay
    private lateinit var appState: AppState

    private val requestNotificationPermission =
        registerForActivityResult(ActivityResultContracts.RequestPermission()) { _ -> }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        SeatMessagingService.ensureNotificationChannels(this)

        settingsStore = SettingsStore(this)
        val apiClient = BackendApiClient(settingsProvider = { settingsStore.load() })
        bmsRelay = BmsWebViewRelay(this)
        appState = AppState(
            appContext = applicationContext,
            settingsStore = settingsStore,
            api = apiClient,
            bmsRelay = bmsRelay,
            scope = lifecycleScope
        )

        requestNotificationsIfNeeded()
        fetchFcmTokenSafely()
        appState.start()
        handleIncomingIntent(intent)

        setContent {
            MySeatTheme {
                BackHandler(enabled = appState.currentScreen != Screen.Home) {
                    appState.navigateBack()
                }

                when (val screen = appState.currentScreen) {
                    Screen.Home -> {
                        HomeScreen(
                            state = appState.homeState,
                            onRefreshAll = appState::refreshHomeState,
                            onOpenSettings = appState::openSettings,
                            onHealthPillClick = appState::openSettings,
                            onAddWatch = appState::openAddWatchBrowse,
                            onOpenWatchDetail = appState::openWatchDetail,
                            onCheckNow = appState::checkNowFromHome,
                            onTogglePause = appState::togglePauseFromHome,
                            onRefreshMovieGroup = appState::refreshMovieGroup,
                            onStopAllForMovie = appState::stopAllForMovie,
                            onCheckShowtimeWatchNow = appState::checkShowtimeWatchNow,
                            onDeleteShowtimeWatch = appState::deleteShowtimeWatch,
                            modifier = Modifier.fillMaxSize()
                        )
                    }
                    is Screen.AddWatch -> {
                        AddWatchScreen(
                            state = appState.addWatchState,
                            onNavigateBack = appState::navigateBack,
                            onBackToMovies = appState::backToMovies,
                            onSelectCity = appState::selectAddWatchCity,
                            onSelectProvider = appState::selectAddWatchProvider,
                            onSearchQueryChange = appState::updateSearchQuery,
                            onSelectMovie = appState::selectMovie,
                            onSelectDate = appState::selectShowtimeDate,
                            onSelectFormat = appState::selectShowtimeFormat,
                            onToggleShowtime = appState::toggleShowtimeSelection,
                            onClearShowtimeSelection = appState::clearShowtimeSelection,
                            onRulesChange = appState::updateAddWatchRules,
                            onPriorityChange = appState::updateAddWatchPriority,
                            onSubmitWatches = appState::submitSelectedWatches,
                            onRetry = appState::retryAddWatch,
                            onLoadDistrictCinemas = appState::loadDistrictCinemasForCurrentCity,
                            onWatchTheaterForNewShows = appState::watchTheaterForNewShows,
                            onToggleFavoriteTheater = appState::toggleFavoriteTheater,
                            modifier = Modifier.fillMaxSize()
                        )
                    }
                    is Screen.Detail -> {
                        val detailState = appState.detailState
                        if (detailState != null) {
                            SeatMapDetailScreen(
                                state = detailState,
                                onNavigateBack = appState::navigateBack,
                                onCheckNow = appState::checkNowInDetail,
                                onUpdateRules = appState::updateRulesInDetail,
                                onOpenProviderApp = appState::openProviderAppFromDetail,
                                onOpenInChrome = appState::openInChromeFromDetail,
                                onTogglePause = appState::togglePauseInDetail,
                                onDeleteWatch = appState::deleteWatchInDetail,
                                modifier = Modifier.fillMaxSize()
                            )
                        } else {
                            HomeScreen(
                                state = appState.homeState,
                                onRefreshAll = appState::refreshHomeState,
                                onOpenSettings = appState::openSettings,
                                onHealthPillClick = appState::openSettings,
                                onAddWatch = appState::openAddWatchBrowse,
                                onOpenWatchDetail = appState::openWatchDetail,
                                onCheckNow = appState::checkNowFromHome,
                                onTogglePause = appState::togglePauseFromHome,
                                onRefreshMovieGroup = appState::refreshMovieGroup,
                                onStopAllForMovie = appState::stopAllForMovie,
                                onCheckShowtimeWatchNow = appState::checkShowtimeWatchNow,
                                onDeleteShowtimeWatch = appState::deleteShowtimeWatch,
                                modifier = Modifier.fillMaxSize()
                            )
                        }
                    }
                    Screen.Settings -> {
                        SettingsScreen(
                            state = appState.settingsState,
                            onNavigateBack = appState::navigateBack,
                            onBackendUrlChange = appState::updateBackendUrl,
                            onBearerTokenChange = appState::updateBearerToken,
                            onTestConnection = appState::testConnection,
                            onHomeCityChange = appState::updateHomeCity,
                            onDefaultRulesChange = appState::updateDefaultRules,
                            onRefreshDiagnostics = appState::refreshDiagnostics,
                            onBmsCookieChange = appState::updateBmsCookieOverride,
                            onDistrictCookieChange = appState::updateDistrictCookieOverride,
                            onSaveCookieOverride = appState::saveCookieOverride,
                            modifier = Modifier.fillMaxSize()
                        )
                    }
                }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        handleIncomingIntent(intent)
    }

    override fun onDestroy() {
        bmsRelay.destroy()
        super.onDestroy()
    }

    private fun handleIncomingIntent(intent: Intent?) {
        if (intent == null) return

        val watchId = intent.getStringExtra(HandoffRouter.EXTRA_OPEN_WATCH_ID)?.trim().orEmpty()
        if (watchId.isNotEmpty()) {
            intent.removeExtra(HandoffRouter.EXTRA_OPEN_WATCH_ID)
            appState.openWatchDetail(watchId)
            return
        }

        if (intent.action == Intent.ACTION_SEND) {
            val extraText = intent.getStringExtra(Intent.EXTRA_TEXT).orEmpty()
            val extraSubject = intent.getStringExtra(Intent.EXTRA_SUBJECT).orEmpty()
            intent.action = null
            val url = BackendApiClient.extractFirstUrl(extraText)
                ?: BackendApiClient.extractFirstUrl(extraSubject)
            if (url != null) {
                appState.openSharedUrl(url)
            } else {
                val rawFallback = extraText.ifBlank { extraSubject }
                if (rawFallback.isNotBlank()) {
                    appState.openInvalidShare(rawFallback)
                }
            }
        }
    }

    private fun requestNotificationsIfNeeded() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            requestNotificationPermission.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
    }

    private fun fetchFcmTokenSafely() {
        runCatching {
            FirebaseMessaging.getInstance().token.addOnSuccessListener { token ->
                if (!token.isNullOrBlank()) {
                    appState.onFcmTokenObtained(token)
                }
            }
        }
    }
}
