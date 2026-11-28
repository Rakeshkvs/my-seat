package com.myseat.app.fcm

import android.app.NotificationManager
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import com.myseat.app.data.BackendApiClient
import com.myseat.app.data.SettingsStore
import com.myseat.app.model.PatchWatchRequest
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch

class NotificationActionsReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != ACTION_STOP_WATCH) return

        val watchId = intent.getStringExtra(EXTRA_WATCH_ID)?.takeIf { it.isNotBlank() } ?: return
        val notificationId = intent.getIntExtra(EXTRA_NOTIFICATION_ID, -1)
        if (notificationId != -1) {
            context.getSystemService(NotificationManager::class.java)?.cancel(notificationId)
        }

        val pendingResult = goAsync()
        val appContext = context.applicationContext
        receiverScope.launch {
            try {
                val settingsStore = SettingsStore(appContext)
                val api = BackendApiClient(
                    settingsProvider = { settingsStore.load() },
                    client = BackendApiClient.fastOkHttpClient()
                )
                api.updateWatch(watchId, PatchWatchRequest(status = "PAUSED"))
            } catch (ce: CancellationException) {
                throw ce
            } catch (_: Throwable) {
                // Best-effort pause; notification has already been dismissed.
            } finally {
                pendingResult.finish()
            }
        }
    }

    companion object {
        const val ACTION_STOP_WATCH = "com.myseat.app.ACTION_STOP_WATCH"
        const val EXTRA_WATCH_ID = "watch_id"
        const val EXTRA_NOTIFICATION_ID = "notification_id"

        private val receiverScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    }
}
