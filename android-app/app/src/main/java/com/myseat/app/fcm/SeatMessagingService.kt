package com.myseat.app.fcm

import android.Manifest
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.drawable.Icon
import android.os.Build
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import com.myseat.app.R
import com.myseat.app.data.BackendApiClient
import com.myseat.app.data.SettingsStore
import com.myseat.app.model.HandoffInfo
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch

class SeatMessagingService : FirebaseMessagingService() {

    override fun onNewToken(token: String) {
        super.onNewToken(token)
        val settingsStore = SettingsStore(applicationContext)
        settingsStore.saveFcmToken(token)

        val current = settingsStore.load()
        if (current.backendUrl.isNotBlank() && current.bearerToken.isNotBlank()) {
            serviceScope.launch {
                try {
                    BackendApiClient(settingsProvider = { settingsStore.load() }).registerDeviceToken(token)
                } catch (ce: CancellationException) {
                    throw ce
                } catch (_: Throwable) {
                }
            }
        }
    }

    override fun onMessageReceived(message: RemoteMessage) {
        super.onMessageReceived(message)
        val data = message.data
        if (data.isEmpty()) return

        ensureNotificationChannels(applicationContext)

        when (data["type"]) {
            "seat_alert" -> showSeatAlert(data)
            "new_show" -> showNewShowAlert(data)
            "watch_failed" -> showWatchFailed(data)
        }
    }

    private fun showSeatAlert(data: Map<String, String>) {
        val watchId = data["watchId"].orEmpty()
        val provider = data["provider"].orEmpty()
        val movieTitle = data["movieTitle"].orEmpty().ifBlank { "Seats Open" }
        val venueName = data["venueName"].orEmpty()
        val showTimeIst = data["showTimeIst"].orEmpty()
        val minAdjacent = data["minAdjacent"]?.toIntOrNull() ?: 1
        val blockSummary = data["blockSummary"].orEmpty()

        val handoff = HandoffInfo(
            bmsEventCode = data["bmsEventCode"].orEmpty(),
            bmsVenueCode = data["bmsVenueCode"].orEmpty(),
            bmsSessionId = data["bmsSessionId"].orEmpty(),
            bmsDateCode = data["bmsDateCode"].orEmpty(),
            districtFrmtId = data["districtFrmtId"].orEmpty(),
            districtContentId = data["districtContentId"].orEmpty(),
            districtEncSessionId = data["districtEncSessionId"].orEmpty()
        )

        val headerLine = listOf(venueName, showTimeIst)
            .filter { it.isNotBlank() }
            .joinToString(" · ")
        val matchLine = if (blockSummary.isNotBlank()) {
            "${minAdjacent}+ open: $blockSummary"
        } else {
            "${minAdjacent}+ seats open"
        }
        val body = listOf(headerLine, matchLine)
            .filter { it.isNotBlank() }
            .joinToString("\n")

        val notificationId = stableNotificationId(watchId, salt = 1)
        val openIntent = HandoffRouter.buildNotificationTapIntent(
            context = this,
            provider = provider,
            watchId = watchId,
            handoff = handoff
        )
        val openPendingIntent = PendingIntent.getActivity(
            this,
            notificationId * 10 + 1,
            openIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )

        val stopIntent = Intent(this, NotificationActionsReceiver::class.java).apply {
            action = NotificationActionsReceiver.ACTION_STOP_WATCH
            putExtra(NotificationActionsReceiver.EXTRA_WATCH_ID, watchId)
            putExtra(NotificationActionsReceiver.EXTRA_NOTIFICATION_ID, notificationId)
        }
        val stopPendingIntent = PendingIntent.getBroadcast(
            this,
            notificationId * 10 + 2,
            stopIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )

        val openAction = Notification.Action.Builder(null as Icon?, "Open", openPendingIntent).build()
        val stopAction = Notification.Action.Builder(null as Icon?, "Stop", stopPendingIntent).build()

        val notification = Notification.Builder(this, CHANNEL_SEAT_ALERTS)
            .setSmallIcon(R.drawable.ic_launcher_foreground)
            .setContentTitle(movieTitle)
            .setContentText(body)
            .setStyle(Notification.BigTextStyle().bigText(body))
            .setContentIntent(openPendingIntent)
            .setAutoCancel(true)
            .addAction(openAction)
            .addAction(stopAction)
            .build()

        postNotification(notificationId, notification)
    }

    private fun showNewShowAlert(data: Map<String, String>) {
        val watchId = data["watchId"].orEmpty()
        val movieTitle = data["movieTitle"].orEmpty().ifBlank { "Movie" }
        val venueName = data["venueName"].orEmpty().ifBlank { "Theater" }
        val showDate = data["showDate"].orEmpty()
        val newShowSummary = data["newShowSummary"].orEmpty().ifBlank { data["newShows"].orEmpty() }

        val title = "New Show — $movieTitle"
        val headerLine = listOf(venueName, showDate)
            .filter { it.isNotBlank() }
            .joinToString(" · ")
        val detailLine = if (newShowSummary.isNotBlank()) "Added: $newShowSummary" else "New showtime added"
        val body = listOf(headerLine, detailLine)
            .filter { it.isNotBlank() }
            .joinToString("\n")

        val notificationId = stableNotificationId(
            watchId.ifBlank { "$movieTitle|$venueName|$showDate" },
            salt = 4
        )
        val openIntent = Intent(this, com.myseat.app.MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        val openPendingIntent = PendingIntent.getActivity(
            this,
            notificationId * 10 + 1,
            openIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )

        val notification = Notification.Builder(this, CHANNEL_SEAT_ALERTS)
            .setSmallIcon(R.drawable.ic_launcher_foreground)
            .setContentTitle(title)
            .setContentText(body)
            .setStyle(Notification.BigTextStyle().bigText(body))
            .setContentIntent(openPendingIntent)
            .setAutoCancel(true)
            .build()

        postNotification(notificationId, notification)
    }

    private fun showWatchFailed(data: Map<String, String>) {
        val watchId = data["watchId"].orEmpty()
        val movieTitle = data["movieTitle"].orEmpty().ifBlank { "Watch" }
        val venueName = data["venueName"].orEmpty()
        val showTimeIst = data["showTimeIst"].orEmpty()
        val error = data["error"].orEmpty().ifBlank { "Repeated polling failures" }

        val title = "Watching Failed — $movieTitle"
        val headerLine = listOf(venueName, showTimeIst)
            .filter { it.isNotBlank() }
            .joinToString(" · ")
        val body = listOf(headerLine, error)
            .filter { it.isNotBlank() }
            .joinToString("\n")

        val notificationId = stableNotificationId(watchId, salt = 2)
        val detailIntent = HandoffRouter.buildOpenWatchDetailIntent(this, watchId)
        val detailPendingIntent = PendingIntent.getActivity(
            this,
            notificationId * 10 + 3,
            detailIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )

        val notification = Notification.Builder(this, CHANNEL_WATCH_FAILURES)
            .setSmallIcon(R.drawable.ic_launcher_foreground)
            .setContentTitle(title)
            .setContentText(body)
            .setStyle(Notification.BigTextStyle().bigText(body))
            .setContentIntent(detailPendingIntent)
            .setAutoCancel(true)
            .build()

        postNotification(notificationId, notification)
    }

    private fun postNotification(notificationId: Int, notification: Notification) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            return
        }
        runCatching {
            getSystemService(NotificationManager::class.java)?.notify(notificationId, notification)
        }
    }

    private fun stableNotificationId(watchId: String, salt: Int): Int {
        // Mask to 27 bits so notificationId * 10 + 3 never overflows signed 32-bit Int.
        val raw = ("$watchId#$salt".hashCode() and 0x07FFFFFF)
        return if (raw == 0) 1000 + salt else raw
    }

    companion object {
        const val CHANNEL_SEAT_ALERTS = "seat_alerts"
        const val CHANNEL_WATCH_FAILURES = "watch_failures"

        private val serviceScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

        fun ensureNotificationChannels(context: Context) {
            val manager = context.getSystemService(NotificationManager::class.java) ?: return

            val seatAlerts = NotificationChannel(
                CHANNEL_SEAT_ALERTS,
                "Seat Alerts",
                NotificationManager.IMPORTANCE_HIGH
            ).apply {
                description = "Instant alerts when matching seats open up"
                enableVibration(true)
            }

            val watchFailures = NotificationChannel(
                CHANNEL_WATCH_FAILURES,
                "Watch Failures",
                NotificationManager.IMPORTANCE_DEFAULT
            ).apply {
                description = "Alerts when monitoring repeatedly fails"
            }

            manager.createNotificationChannel(seatAlerts)
            manager.createNotificationChannel(watchFailures)
        }
    }
}
