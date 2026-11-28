package com.myseat.app.fcm

import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.net.Uri
import com.myseat.app.MainActivity
import com.myseat.app.model.HandoffInfo
import java.net.URLEncoder
import java.nio.charset.StandardCharsets

object HandoffRouter {
    const val EXTRA_OPEN_WATCH_ID = "open_watch_id"

    const val BMS_PACKAGE = "com.bt.bms"
    const val CHROME_PACKAGE = "com.android.chrome"
    const val DISTRICT_PACKAGE = "com.application.zomato.district"

    fun buildBmsSeatLayoutUrl(handoff: HandoffInfo): String? {
        val eventCode = handoff.bmsEventCode.trim()
        val venueCode = handoff.bmsVenueCode.trim()
        val sessionId = handoff.bmsSessionId.trim()
        val dateCode = handoff.bmsDateCode.trim()
        if (eventCode.isEmpty() || venueCode.isEmpty() || sessionId.isEmpty() || dateCode.isEmpty()) {
            return null
        }
        return "https://in.bookmyshow.com/seat-layout/${urlEncode(eventCode)}/${urlEncode(venueCode)}/${urlEncode(sessionId)}/${urlEncode(dateCode)}"
    }

    fun buildDistrictChromeSeatLayoutUrl(handoff: HandoffInfo): String? {
        val frmtId = handoff.districtFrmtId.trim()
        val encSessionId = handoff.districtEncSessionId.trim()
        val contentId = handoff.districtContentId.trim()
        if (frmtId.isEmpty() || encSessionId.isEmpty() || contentId.isEmpty()) {
            return null
        }
        return "https://www.district.in/movies/seat-layout/${urlEncode(frmtId)}" +
            "?encsessionid=${urlEncode(encSessionId)}" +
            "&freeseating=false&fromsessions=true&type=MOVIES" +
            "&contentid=${urlEncode(contentId)}"
    }

    fun buildDistrictAppMovieUrl(citySlug: String, contentId: String): String? {
        val rawContentId = contentId.trim()
        if (rawContentId.isEmpty()) return null
        val cleanContentId = rawContentId.removePrefix("MV").removePrefix("mv")
        if (cleanContentId.isEmpty()) return null
        val slug = citySlug.trim().ifBlank { "hyderabad" }
        return "https://www.district.in/movies/movie-tickets-in-${urlEncode(slug)}-MV${urlEncode(cleanContentId)}"
    }

    fun openBmsSeatLayout(
        context: Context,
        handoff: HandoffInfo,
        fallbackWatchId: String
    ) {
        val url = buildBmsSeatLayoutUrl(handoff)
        if (url != null && launchViewUrl(context, url, preferredPackage = BMS_PACKAGE)) {
            return
        }
        if (fallbackWatchId.isNotBlank()) {
            startActivitySafely(context, buildOpenWatchDetailIntent(context, fallbackWatchId))
        }
    }

    fun openDistrictWebSeatMapInChrome(
        context: Context,
        handoff: HandoffInfo
    ): Boolean {
        val url = buildDistrictChromeSeatLayoutUrl(handoff) ?: return false
        return launchViewUrl(context, url, preferredPackage = CHROME_PACKAGE)
    }

    fun openDistrictApp(
        context: Context,
        citySlug: String,
        contentId: String
    ): Boolean {
        val url = buildDistrictAppMovieUrl(citySlug, contentId) ?: return false
        return launchViewUrl(context, url, preferredPackage = DISTRICT_PACKAGE)
    }

    fun buildNotificationTapIntent(
        context: Context,
        provider: String,
        watchId: String,
        handoff: HandoffInfo
    ): Intent {
        if (provider.equals("bms", ignoreCase = true)) {
            val bmsUrl = buildBmsSeatLayoutUrl(handoff)
            if (bmsUrl != null) {
                val uri = Uri.parse(bmsUrl)
                val bmsAppIntent = Intent(Intent.ACTION_VIEW, uri).apply {
                    setPackage(BMS_PACKAGE)
                    addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                }
                if (bmsAppIntent.resolveActivity(context.packageManager) != null) {
                    return bmsAppIntent
                }
                val browserIntent = Intent(Intent.ACTION_VIEW, uri).apply {
                    addCategory(Intent.CATEGORY_BROWSABLE)
                    addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                }
                if (browserIntent.resolveActivity(context.packageManager) != null) {
                    return browserIntent
                }
            }
        }
        return buildOpenWatchDetailIntent(context, watchId)
    }

    fun buildOpenWatchDetailIntent(context: Context, watchId: String): Intent =
        Intent(context, MainActivity::class.java).apply {
            if (watchId.isNotBlank()) {
                putExtra(EXTRA_OPEN_WATCH_ID, watchId)
            }
            addFlags(
                Intent.FLAG_ACTIVITY_NEW_TASK or
                    Intent.FLAG_ACTIVITY_SINGLE_TOP or
                    Intent.FLAG_ACTIVITY_CLEAR_TOP
            )
        }

    private fun launchViewUrl(
        context: Context,
        url: String,
        preferredPackage: String
    ): Boolean {
        val uri = Uri.parse(url)
        val pm = context.packageManager

        val targeted = Intent(Intent.ACTION_VIEW, uri).apply {
            setPackage(preferredPackage)
            if (context !is Activity) addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
        if (targeted.resolveActivity(pm) != null && startActivitySafely(context, targeted)) {
            return true
        }

        val fallback = Intent(Intent.ACTION_VIEW, uri).apply {
            addCategory(Intent.CATEGORY_BROWSABLE)
            if (context !is Activity) addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
        return fallback.resolveActivity(pm) != null && startActivitySafely(context, fallback)
    }

    private fun startActivitySafely(context: Context, intent: Intent): Boolean =
        try {
            context.startActivity(intent)
            true
        } catch (_: ActivityNotFoundException) {
            false
        }

    private fun urlEncode(value: String): String =
        URLEncoder.encode(value, StandardCharsets.UTF_8.name()).replace("+", "%20")
}
