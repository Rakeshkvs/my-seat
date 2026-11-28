package com.myseat.app.data

import android.annotation.SuppressLint
import android.content.Context
import android.os.Handler
import android.os.Looper
import android.webkit.CookieManager
import android.webkit.JavascriptInterface
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeout
import org.json.JSONObject
import java.io.IOException
import java.net.URI
import java.net.URLDecoder
import java.net.URLEncoder
import java.nio.charset.StandardCharsets
import java.util.UUID
import java.util.concurrent.ConcurrentHashMap

class BmsWebViewRelay(
    private val context: Context
) {
    private data class FetchResult(val status: Int, val body: String)

    private val appContext = context.applicationContext
    private val mainHandler = Handler(Looper.getMainLooper())
    private val mutex = Mutex()
    private val bmsId: String = UUID.randomUUID().toString()
    private val pendingFetches = ConcurrentHashMap<String, CompletableDeferred<FetchResult>>()

    @Volatile
    private var webView: WebView? = null

    @Volatile
    private var originWarmed: Boolean = false

    @Volatile
    private var isDestroyed: Boolean = false

    @Volatile
    private var warmDeferred: CompletableDeferred<Unit>? = null

    @Volatile
    private var redirectDeferred: CompletableDeferred<String>? = null

    suspend fun fetchRegionsJson(): String = fetchJson(buildRegionsUrl())

    suspend fun fetchMoviesPageJson(
        regionSlug: String,
        scrollId: String? = null,
        pageId: Int = 1
    ): String = fetchJson(buildMoviesPageUrl(regionSlug, scrollId, pageId))

    suspend fun fetchShowtimesByEventJson(
        eventCode: String,
        dateCode: String,
        regionCode: String
    ): String = fetchJson(buildShowtimesByEventUrl(eventCode, dateCode, regionCode))

    suspend fun fetchSeatLayoutPrimaryJson(
        eventCode: String,
        dateCode: String,
        regionCode: String,
        venueCode: String
    ): String = fetchJson(buildSeatLayoutPrimaryUrl(eventCode, dateCode, regionCode, venueCode))

    suspend fun fetchMovieFormatEventCodes(movieUrl: String): List<String> {
        val trimmed = movieUrl.trim()
        if (!isBmsWebHost(trimmed)) return emptyList()
        val html = fetchJson(trimmed, accept = "text/html,*/*")
        return extractBookTicketsEventCodes(html)
    }

    suspend fun resolveRedirectUrl(shortUrl: String): String {
        val trimmed = shortUrl.trim()
        if (trimmed.isEmpty()) throw IllegalArgumentException("shortUrl must not be blank")

        return mutex.withLock {
            check(!isDestroyed) { "BmsWebViewRelay has been destroyed" }
            originWarmed = false
            val deferred = CompletableDeferred<String>()
            redirectDeferred = deferred
            try {
                withContext(Dispatchers.Main) {
                    val wv = getOrCreateWebViewOnMain()
                    wv.loadUrl(trimmed)
                }
                withTimeout(TIMEOUT_MS) {
                    deferred.await()
                }
            } finally {
                if (redirectDeferred === deferred) {
                    redirectDeferred = null
                }
            }
        }
    }

    fun destroy() {
        isDestroyed = true
        originWarmed = false
        warmDeferred?.cancel()
        warmDeferred = null
        redirectDeferred?.cancel()
        redirectDeferred = null
        pendingFetches.values.forEach { it.cancel() }
        pendingFetches.clear()

        val destroyBlock = {
            webView?.let { wv ->
                wv.stopLoading()
                wv.removeJavascriptInterface(BRIDGE_NAME)
                wv.destroy()
            }
            webView = null
        }
        if (Looper.myLooper() == Looper.getMainLooper()) {
            destroyBlock()
        } else {
            mainHandler.post(destroyBlock)
        }
    }

    private suspend fun fetchJson(
        url: String,
        accept: String = "application/json"
    ): String = mutex.withLock {
        ensureWarmedLocked()

        val requestId = UUID.randomUUID().toString()
        val deferred = CompletableDeferred<FetchResult>()
        pendingFetches[requestId] = deferred

        val script = """
            (function() {
              var rid = ${JSONObject.quote(requestId)};
              var targetUrl = ${JSONObject.quote(url)};
              var bmsId = ${JSONObject.quote(bmsId)};
              var acceptHeader = ${JSONObject.quote(accept)};
              fetch(targetUrl, {
                method: 'GET',
                credentials: 'include',
                headers: {
                  'x-app-code': 'MOBAND2',
                  'x-bms-id': bmsId,
                  'x-platform': 'WEB',
                  'Accept': acceptHeader
                }
              }).then(function(resp) {
                return resp.text().then(function(text) {
                  $BRIDGE_NAME.onFetchComplete(rid, resp.status, text || '');
                });
              }).catch(function(err) {
                $BRIDGE_NAME.onFetchComplete(rid, -1, String(err));
              });
            })();
        """.trimIndent()

        try {
            withContext(Dispatchers.Main) {
                check(!isDestroyed) { "BmsWebViewRelay has been destroyed" }
                val wv = getOrCreateWebViewOnMain()
                wv.evaluateJavascript(script, null)
            }
            val result = withTimeout(TIMEOUT_MS) {
                deferred.await()
            }
            if (result.status !in 200..299) {
                throw IOException("BMS WebView fetch failed (${result.status}): ${result.body.take(200)}")
            }
            result.body
        } finally {
            pendingFetches.remove(requestId)
        }
    }

    private suspend fun ensureWarmedLocked() {
        if (originWarmed) {
            val onBmsOrigin = withContext(Dispatchers.Main) {
                !isDestroyed && isBmsWebHost(webView?.url.orEmpty())
            }
            if (onBmsOrigin) return
        }
        check(!isDestroyed) { "BmsWebViewRelay has been destroyed" }
        originWarmed = false

        val deferred = CompletableDeferred<Unit>()
        warmDeferred = deferred
        try {
            withContext(Dispatchers.Main) {
                val wv = getOrCreateWebViewOnMain()
                wv.loadUrl(BMS_ORIGIN_URL)
            }
            withTimeout(TIMEOUT_MS) {
                deferred.await()
            }
            originWarmed = true
        } finally {
            if (warmDeferred === deferred) {
                warmDeferred = null
            }
        }
    }

    @SuppressLint("SetJavaScriptEnabled")
    private fun getOrCreateWebViewOnMain(): WebView {
        webView?.let { return it }

        val cookieManager = CookieManager.getInstance()
        cookieManager.setAcceptCookie(true)

        val wv = WebView(appContext).apply {
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.allowFileAccess = false
            settings.allowContentAccess = false
            settings.loadsImagesAutomatically = false
            settings.blockNetworkImage = true
            addJavascriptInterface(FetchBridge(), BRIDGE_NAME)
            webViewClient = RelayWebViewClient()
        }
        cookieManager.setAcceptThirdPartyCookies(wv, true)
        webView = wv
        return wv
    }

    private inner class FetchBridge {
        @JavascriptInterface
        fun onFetchComplete(requestId: String, status: Int, body: String) {
            pendingFetches.remove(requestId)?.complete(FetchResult(status, body))
        }
    }

    private inner class RelayWebViewClient : WebViewClient() {
        override fun shouldOverrideUrlLoading(view: WebView?, request: WebResourceRequest?): Boolean {
            val nextUrl = request?.url?.toString() ?: return false
            return handleUrlIntercept(view, nextUrl)
        }

        @Deprecated("Deprecated in Java")
        override fun shouldOverrideUrlLoading(view: WebView?, url: String?): Boolean {
            val nextUrl = url ?: return false
            return handleUrlIntercept(view, nextUrl)
        }

        override fun onPageFinished(view: WebView?, url: String?) {
            val loadedUrl = url ?: return
            if (isBmsWebHost(loadedUrl)) {
                originWarmed = true
                warmDeferred?.complete(Unit)
                redirectDeferred?.complete(loadedUrl)
            }
        }

        override fun onReceivedError(
            view: WebView?,
            request: WebResourceRequest?,
            error: WebResourceError?
        ) {
            if (request?.isForMainFrame != true) return
            val failedUrl = request.url?.toString().orEmpty()
            if (failedUrl.startsWith("intent://", ignoreCase = true)) return

            val message = error?.description?.toString() ?: "WebView navigation error"
            warmDeferred?.completeExceptionally(IOException("BMS warm failed: $message"))
            redirectDeferred?.completeExceptionally(IOException("BMS redirect failed: $message"))
        }

        private fun handleUrlIntercept(view: WebView?, nextUrl: String): Boolean {
            if (nextUrl.startsWith("intent://", ignoreCase = true)) {
                val fallback = extractIntentFallbackUrl(nextUrl)
                if (fallback != null) {
                    if (isBmsWebHost(fallback)) {
                        redirectDeferred?.complete(fallback)
                    } else if (isAllowedRelayHost(fallback)) {
                        view?.loadUrl(fallback)
                    }
                }
                return true
            }
            return !isAllowedRelayHost(nextUrl)
        }
    }

    companion object {
        private const val BMS_ORIGIN_URL = "https://in.bookmyshow.com/"
        private const val BRIDGE_NAME = "MySeatBridge"
        private const val TIMEOUT_MS = 20_000L

        private val INTENT_FALLBACK_REGEX = Regex("""(?:^|;)S\.browser_fallback_url=([^;]+)""")
        private val BOOK_TICKETS_OPTIONS_REGEX = Regex(""""options"\s*:\s*\[(.*?)\]\s*\}\s*,\s*"analytics"\s*:\s*\{\s*"screen_name"\s*:\s*"movie_synopsis"""")
        private val EVENT_CODE_FIELD_REGEX = Regex(""""eventCode"\s*:\s*"(ET\d+)"""")
        private val BUYTICKETS_EVENT_REGEX = Regex("""/buytickets/(ET\d+)""", RegexOption.IGNORE_CASE)

        internal fun extractBookTicketsEventCodes(html: String): List<String> {
            val codes = linkedSetOf<String>()
            val optionsMatch = BOOK_TICKETS_OPTIONS_REGEX.find(html)
            if (optionsMatch != null) {
                EVENT_CODE_FIELD_REGEX.findAll(optionsMatch.groupValues[1]).forEach {
                    codes.add(it.groupValues[1])
                }
            }
            if (codes.isEmpty()) {
                val anchorIdx = html.indexOf("\"Select language and format\"")
                if (anchorIdx >= 0) {
                    val endIdx = (anchorIdx + 4000).coerceAtMost(html.length)
                    EVENT_CODE_FIELD_REGEX.findAll(html.substring(anchorIdx, endIdx)).forEach {
                        codes.add(it.groupValues[1])
                    }
                }
            }
            if (codes.isEmpty()) {
                BUYTICKETS_EVENT_REGEX.findAll(html).forEach {
                    codes.add(it.groupValues[1].uppercase())
                }
            }
            return codes.toList()
        }

        internal fun buildRegionsUrl(): String =
            "https://in.bookmyshow.com/api/explore/v1/discover/regions"

        internal fun buildMoviesPageUrl(
            regionSlug: String,
            scrollId: String? = null,
            pageId: Int = 1
        ): String {
            val base = "https://in.bookmyshow.com/api/explore/v1/discover/movies-${encodeComponent(regionSlug.trim())}"
            if (scrollId.isNullOrBlank()) return base
            return "$base?scrollId=${encodeComponent(scrollId)}&pageId=$pageId"
        }

        internal fun buildShowtimesByEventUrl(
            eventCode: String,
            dateCode: String,
            regionCode: String
        ): String =
            "https://in.bookmyshow.com/api/v3/mobile/showtimes/byevent" +
                "?eventCode=${encodeComponent(eventCode.trim())}" +
                "&dateCode=${encodeComponent(dateCode.trim())}" +
                "&regionCode=${encodeComponent(regionCode.trim())}"

        internal fun buildSeatLayoutPrimaryUrl(
            eventCode: String,
            dateCode: String,
            regionCode: String,
            venueCode: String
        ): String =
            "https://in.bookmyshow.com/api/movies-data/seatlayout/v1/primary" +
                "?eventCode=${encodeComponent(eventCode.trim())}" +
                "&dateCode=${encodeComponent(dateCode.trim())}" +
                "&regionCode=${encodeComponent(regionCode.trim())}" +
                "&venueCode=${encodeComponent(venueCode.trim())}"

        internal fun extractIntentFallbackUrl(intentUrl: String): String? {
            val match = INTENT_FALLBACK_REGEX.find(intentUrl) ?: return null
            val raw = match.groupValues[1]
            return runCatching {
                URLDecoder.decode(raw.replace("+", "%2B"), StandardCharsets.UTF_8.name())
            }.getOrNull()?.takeIf { it.isNotBlank() }
        }

        internal fun isBmsWebHost(url: String): Boolean {
            val parsed = runCatching { java.net.URL(url) }.getOrNull() ?: return false
            if (!parsed.protocol.equals("https", ignoreCase = true)) return false
            val host = parsed.host?.lowercase() ?: return false
            return host == "in.bookmyshow.com" || host == "www.bookmyshow.com"
        }

        internal fun isAllowedRelayHost(url: String): Boolean {
            val parsed = runCatching { java.net.URL(url) }.getOrNull() ?: return false
            if (!parsed.protocol.equals("https", ignoreCase = true)) return false
            val host = parsed.host?.lowercase() ?: return false
            return host == "bookmy.show" ||
                host == "bookmyshow.com" ||
                host.endsWith(".bookmyshow.com")
        }

        private fun encodeComponent(value: String): String =
            URLEncoder.encode(value, StandardCharsets.UTF_8.name()).replace("+", "%20")
    }
}
