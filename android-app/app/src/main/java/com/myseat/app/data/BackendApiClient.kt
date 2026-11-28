package com.myseat.app.data

import com.myseat.app.model.BmsParseMoviesRequest
import com.myseat.app.model.BmsParseMoviesResponse
import com.myseat.app.model.BmsParseRegionsRequest
import com.myseat.app.model.BmsParseShowtimesRequest
import com.myseat.app.model.BulkWatchRequest
import com.myseat.app.model.BulkWatchResponse
import com.myseat.app.model.CheckNowResponse
import com.myseat.app.model.CitiesResponse
import com.myseat.app.model.CookieSettingsRequest
import com.myseat.app.model.CreateShowtimeWatchRequest
import com.myseat.app.model.DeviceTokenRequest
import com.myseat.app.model.DiscoverCinemasResponse
import com.myseat.app.model.DiscoveredShowtimeDTO
import com.myseat.app.model.HealthResponse
import com.myseat.app.model.MoviesResponse
import com.myseat.app.model.OkResponse
import com.myseat.app.model.PatchWatchRequest
import com.myseat.app.model.PatchWatchResponse
import com.myseat.app.model.ResolveShareRequest
import com.myseat.app.model.ResolveShareResponse
import com.myseat.app.model.SeatMapResponse
import com.myseat.app.model.SeatRules
import com.myseat.app.model.ShowtimeWatchResponse
import com.myseat.app.model.ShowtimesResponse
import com.myseat.app.model.StateResponse
import com.myseat.app.model.StopAllResponse
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.DeserializationStrategy
import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationStrategy
import kotlinx.serialization.json.Json
import kotlinx.serialization.serializer
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import java.util.concurrent.TimeUnit

class ApiException(
    val statusCode: Int,
    override val message: String
) : Exception(message)

@Serializable
private data class ApiErrorBody(
    val error: String = "",
    val message: String = ""
)

class BackendApiClient(
    private val settingsProvider: () -> AppSettings,
    private val client: OkHttpClient = defaultOkHttpClient()
) {
    private val json = Json {
        ignoreUnknownKeys = true
        encodeDefaults = true
        coerceInputValues = true
    }

    suspend fun health(): HealthResponse =
        get(pathSegments = listOf("health"), requiresAuth = false)

    suspend fun registerDeviceToken(token: String): OkResponse =
        post(
            pathSegments = listOf("api", "device", "token"),
            body = DeviceTokenRequest(token = token)
        )

    suspend fun getState(): StateResponse =
        get(pathSegments = listOf("api", "state"))

    suspend fun discoverDistrictCities(): CitiesResponse =
        get(
            pathSegments = listOf("api", "discover", "cities"),
            queryParams = mapOf("provider" to "district")
        )

    suspend fun discoverDistrictMovies(city: String): MoviesResponse =
        get(
            pathSegments = listOf("api", "discover", "movies"),
            queryParams = mapOf(
                "provider" to "district",
                "city" to city
            )
        )

    suspend fun discoverDistrictShowtimes(
        city: String,
        movieId: String,
        date: String
    ): ShowtimesResponse =
        get(
            pathSegments = listOf("api", "discover", "showtimes"),
            queryParams = mapOf(
                "provider" to "district",
                "city" to city,
                "movieId" to movieId,
                "date" to date
            )
        )

    suspend fun discoverDistrictCinemas(city: String): DiscoverCinemasResponse =
        get(
            pathSegments = listOf("api", "discover", "cinemas"),
            queryParams = mapOf(
                "provider" to "district",
                "city" to city
            )
        )

    suspend fun createShowtimeWatch(req: CreateShowtimeWatchRequest): ShowtimeWatchResponse =
        post(
            pathSegments = listOf("api", "showtime-watches"),
            body = req
        )

    suspend fun deleteShowtimeWatch(id: String): OkResponse =
        executeRequest(
            method = "DELETE",
            pathSegments = listOf("api", "showtime-watches", id),
            body = null,
            deserializer = serializer()
        )

    suspend fun checkShowtimeWatchNow(id: String): ShowtimeWatchResponse =
        executeRequest(
            method = "POST",
            pathSegments = listOf("api", "showtime-watches", id, "check-now"),
            body = emptyJsonBody(),
            deserializer = serializer()
        )

    suspend fun parseBmsRegions(rawJson: String): CitiesResponse =
        post(
            pathSegments = listOf("api", "bms", "parse-regions"),
            body = BmsParseRegionsRequest(rawJson = rawJson)
        )

    suspend fun parseBmsMovies(
        pages: List<String>,
        regionSlug: String
    ): BmsParseMoviesResponse =
        post(
            pathSegments = listOf("api", "bms", "parse-movies"),
            body = BmsParseMoviesRequest(pages = pages, regionSlug = regionSlug)
        )

    suspend fun parseBmsShowtimes(
        kind: String,
        rawJson: String,
        city: String,
        citySlug: String,
        regionCode: String
    ): ShowtimesResponse =
        post(
            pathSegments = listOf("api", "bms", "parse-showtimes"),
            body = BmsParseShowtimesRequest(
                kind = kind,
                rawJson = rawJson,
                city = city,
                citySlug = citySlug,
                regionCode = regionCode
            )
        )

    suspend fun resolveShare(
        url: String,
        city: String,
        citySlug: String,
        rawJson: String = ""
    ): ResolveShareResponse =
        post(
            pathSegments = listOf("api", "resolve-share"),
            body = ResolveShareRequest(
                url = url,
                city = city,
                citySlug = citySlug,
                rawJson = rawJson
            )
        )

    suspend fun createWatchesBulk(
        shows: List<DiscoveredShowtimeDTO>,
        rules: SeatRules,
        priority: Boolean = false
    ): BulkWatchResponse =
        post(
            pathSegments = listOf("api", "watches", "bulk"),
            body = BulkWatchRequest(
                shows = shows,
                rules = rules,
                priority = priority
            )
        )

    suspend fun updateWatch(id: String, req: PatchWatchRequest): PatchWatchResponse =
        requestWithBody(
            method = "PATCH",
            pathSegments = listOf("api", "watches", id),
            body = req
        )

    suspend fun deleteWatch(id: String): OkResponse =
        executeRequest(
            method = "DELETE",
            pathSegments = listOf("api", "watches", id),
            body = null,
            deserializer = serializer()
        )

    suspend fun stopAllForMovie(groupKey: String): StopAllResponse =
        executeRequest(
            method = "POST",
            pathSegments = listOf("api", "movies", groupKey, "stop-all"),
            body = emptyJsonBody(),
            deserializer = serializer()
        )

    suspend fun getSeatMap(watchId: String): SeatMapResponse =
        get(pathSegments = listOf("api", "watches", watchId, "seatmap"))

    suspend fun checkNow(watchId: String): CheckNowResponse =
        executeRequest(
            method = "POST",
            pathSegments = listOf("api", "watches", watchId, "check-now"),
            body = emptyJsonBody(),
            deserializer = serializer()
        )

    suspend fun updateCookies(provider: String, cookie: String): OkResponse =
        requestWithBody(
            method = "PUT",
            pathSegments = listOf("api", "settings", "cookies"),
            body = CookieSettingsRequest(provider = provider, cookie = cookie)
        )

    private suspend inline fun <reified Res> get(
        pathSegments: List<String>,
        queryParams: Map<String, String> = emptyMap(),
        requiresAuth: Boolean = true
    ): Res = executeRequest(
        method = "GET",
        pathSegments = pathSegments,
        queryParams = queryParams,
        body = null,
        requiresAuth = requiresAuth,
        deserializer = serializer()
    )

    private suspend inline fun <reified Req, reified Res> post(
        pathSegments: List<String>,
        body: Req,
        requiresAuth: Boolean = true
    ): Res = requestWithBody(
        method = "POST",
        pathSegments = pathSegments,
        body = body,
        requiresAuth = requiresAuth
    )

    private suspend inline fun <reified Req, reified Res> requestWithBody(
        method: String,
        pathSegments: List<String>,
        body: Req,
        requiresAuth: Boolean = true
    ): Res = executeWithJsonBody(
        method = method,
        pathSegments = pathSegments,
        reqSerializer = serializer(),
        reqBody = body,
        requiresAuth = requiresAuth,
        resDeserializer = serializer()
    )

    private fun emptyJsonBody(): RequestBody = "{}".toRequestBody(JSON_MEDIA_TYPE)

    private suspend fun <Req, Res> executeWithJsonBody(
        method: String,
        pathSegments: List<String>,
        reqSerializer: SerializationStrategy<Req>,
        reqBody: Req,
        requiresAuth: Boolean,
        resDeserializer: DeserializationStrategy<Res>
    ): Res {
        val payload = json.encodeToString(reqSerializer, reqBody).toRequestBody(JSON_MEDIA_TYPE)
        return executeRequest(
            method = method,
            pathSegments = pathSegments,
            body = payload,
            requiresAuth = requiresAuth,
            deserializer = resDeserializer
        )
    }

    private suspend fun <Res> executeRequest(
        method: String,
        pathSegments: List<String>,
        queryParams: Map<String, String> = emptyMap(),
        body: RequestBody? = null,
        requiresAuth: Boolean = true,
        deserializer: DeserializationStrategy<Res>
    ): Res = withContext(Dispatchers.IO) {
        val settings = settingsProvider()
        val url = buildUrl(settings.backendUrl, pathSegments, queryParams)

        val builder = Request.Builder()
            .url(url)
            .header("Accept", "application/json")

        if (requiresAuth) {
            val token = settings.bearerToken.trim()
            builder.header("Authorization", "Bearer $token")
        }

        when (method) {
            "GET" -> builder.get()
            "DELETE" -> builder.delete(body)
            else -> builder.method(method, body ?: ByteArray(0).toRequestBody(null))
        }

        client.newCall(builder.build()).execute().use { response ->
            val rawBody = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                throw ApiException(
                    statusCode = response.code,
                    message = extractErrorMessage(response.code, response.message, rawBody)
                )
            }
            json.decodeFromString(deserializer, rawBody)
        }
    }

    private fun buildUrl(
        baseUrl: String,
        pathSegments: List<String>,
        queryParams: Map<String, String>
    ): HttpUrl {
        val normalizedBase = baseUrl.trim().trimEnd('/')
        val parsed = normalizedBase.toHttpUrlOrNull()
            ?: throw ApiException(0, "Invalid backend URL: $baseUrl")

        val builder = parsed.newBuilder()
        for (segment in pathSegments) {
            builder.addPathSegment(segment)
        }
        for ((key, value) in queryParams) {
            builder.addQueryParameter(key, value)
        }
        return builder.build()
    }

    private fun extractErrorMessage(code: Int, httpMessage: String, rawBody: String): String {
        val trimmed = rawBody.trim()
        if (trimmed.isNotEmpty()) {
            val decoded = runCatching { json.decodeFromString<ApiErrorBody>(trimmed) }.getOrNull()
            val candidate = decoded?.error?.takeIf { it.isNotBlank() }
                ?: decoded?.message?.takeIf { it.isNotBlank() }
            if (candidate != null) return candidate
            return trimmed.take(300)
        }
        return httpMessage.ifBlank { "HTTP $code" }
    }

    companion object {
        private val JSON_MEDIA_TYPE = "application/json; charset=utf-8".toMediaType()
        private val URL_REGEX = Regex("""https?://[^\s<>"'\]]+""", RegexOption.IGNORE_CASE)

        fun defaultOkHttpClient(): OkHttpClient = OkHttpClient.Builder()
            .connectTimeout(15, TimeUnit.SECONDS)
            .readTimeout(25, TimeUnit.SECONDS)
            .writeTimeout(15, TimeUnit.SECONDS)
            .build()

        fun fastOkHttpClient(): OkHttpClient = OkHttpClient.Builder()
            .connectTimeout(4, TimeUnit.SECONDS)
            .readTimeout(5, TimeUnit.SECONDS)
            .writeTimeout(4, TimeUnit.SECONDS)
            .build()

        fun extractFirstUrl(sharedText: String): String? {
            val match = URL_REGEX.find(sharedText) ?: return null
            var url = match.value
            while (url.isNotEmpty() && url.last() in charArrayOf('.', ',', '!', '?', ';', ':', ')', ']', '"', '\'')) {
                url = url.dropLast(1)
            }
            return url.takeIf { it.startsWith("http://", ignoreCase = true) || it.startsWith("https://", ignoreCase = true) }
        }
    }
}
