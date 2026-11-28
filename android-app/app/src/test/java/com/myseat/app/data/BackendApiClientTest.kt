package com.myseat.app.data

import com.myseat.app.model.CreateShowtimeWatchRequest
import com.myseat.app.model.PatchWatchRequest
import kotlinx.coroutines.runBlocking
import okhttp3.Interceptor
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Response
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test

class BackendApiClientTest {

    @Test
    fun authHeaderAndUrlEncodingAndErrorHandlingWorkAcrossEndpoints() = runBlocking {
        val recordedRequests = mutableListOf<okhttp3.Request>()

        val mockInterceptor = Interceptor { chain ->
            val req = chain.request()
            recordedRequests.add(req)
            val path = req.url.encodedPath
            val (code, jsonBody) = when {
                path == "/health" -> 200 to """{"ok":true,"uptimeSec":42}"""
                path.startsWith("/api/movies/") && path.endsWith("/stop-all") ->
                    200 to """{"stoppedCount":3}"""
                path == "/api/watches/w_1" && req.method == "PATCH" ->
                    404 to """{"error":"watch not found"}"""
                path == "/api/discover/cinemas" ->
                    200 to """{"cinemas":[{"id":"AMBC","name":"AMB Cinemas","address":"Hyderabad"}]}"""
                path == "/api/showtime-watches" && req.method == "POST" ->
                    200 to """{"watch":{"id":"sw_1","provider":"district","movieTitle":"ENE","venueCode":"AMBC","venueName":"AMB Cinemas","showDate":"2026-11-28","knownSessionCount":2}}"""
                path == "/api/showtime-watches/sw_1/check-now" && req.method == "POST" ->
                    200 to """{"watch":{"id":"sw_1","provider":"district","movieTitle":"ENE","venueCode":"AMBC","venueName":"AMB Cinemas","showDate":"2026-11-28","knownSessionCount":3,"newShows":["07:30 PM · 2D"]}}"""
                else -> 200 to """{"ok":true}"""
            }
            Response.Builder()
                .request(req)
                .protocol(Protocol.HTTP_1_1)
                .code(code)
                .message(if (code == 200) "OK" else "Not Found")
                .body(jsonBody.toResponseBody("application/json".toMediaType()))
                .build()
        }

        val client = OkHttpClient.Builder().addInterceptor(mockInterceptor).build()
        val api = BackendApiClient(
            settingsProvider = {
                AppSettings(
                    backendUrl = "https://myseat.duckdns.org/",
                    bearerToken = "secret-token"
                )
            },
            client = client
        )

        val health = api.health()
        assertTrue(health.ok)
        assertEquals(42L, health.uptimeSec)
        assertNull(recordedRequests[0].header("Authorization"))

        val stopped = api.stopAllForMovie("ene repeat|hyderabad")
        assertEquals(3, stopped.stoppedCount)
        assertEquals("Bearer secret-token", recordedRequests[1].header("Authorization"))
        assertEquals(
            "/api/movies/ene%20repeat%7Chyderabad/stop-all",
            recordedRequests[1].url.encodedPath
        )

        try {
            api.updateWatch("w_1", PatchWatchRequest(status = "PAUSED"))
            fail("Expected ApiException")
        } catch (e: ApiException) {
            assertEquals(404, e.statusCode)
            assertEquals("watch not found", e.message)
        }

        val cinemas = api.discoverDistrictCinemas("Hyderabad")
        assertEquals(1, cinemas.cinemas.size)
        assertEquals("AMBC", cinemas.cinemas.first().id)

        val createdSw = api.createShowtimeWatch(
            CreateShowtimeWatchRequest(
                provider = "district",
                movieTitle = "ENE",
                movieId = "MV1",
                city = "Hyderabad",
                citySlug = "hyderabad",
                cityId = 12,
                venueCode = "AMBC",
                venueName = "AMB Cinemas",
                showDate = "2026-11-28",
                knownSessionIds = listOf("10", "20")
            )
        )
        assertEquals("sw_1", createdSw.watch.id)

        val checkedSw = api.checkShowtimeWatchNow("sw_1")
        assertEquals(listOf("07:30 PM · 2D"), checkedSw.watch.newShows)

        val deletedSw = api.deleteShowtimeWatch("sw_1")
        assertTrue(deletedSw.ok)
    }

    @Test
    fun bmsWebViewRelayUrlsAndIntentFallbackExtractionMatchSpec() {
        assertEquals(
            "https://in.bookmyshow.com/api/explore/v1/discover/regions",
            BmsWebViewRelay.buildRegionsUrl()
        )
        assertEquals(
            "https://in.bookmyshow.com/api/explore/v1/discover/movies-hyderabad",
            BmsWebViewRelay.buildMoviesPageUrl("hyderabad")
        )
        assertEquals(
            "https://in.bookmyshow.com/api/explore/v1/discover/movies-hyderabad?scrollId=abc%2B1&pageId=2",
            BmsWebViewRelay.buildMoviesPageUrl("hyderabad", scrollId = "abc+1", pageId = 2)
        )

        val primaryUrl = BmsWebViewRelay.buildSeatLayoutPrimaryUrl(
            eventCode = "ET00506990",
            dateCode = "20261128",
            regionCode = "HYD",
            venueCode = "ACAS"
        )
        assertTrue(primaryUrl.startsWith("https://in.bookmyshow.com/api/movies-data/seatlayout/v1/primary?"))
        assertFalse(primaryUrl.contains("sessionId"))
        assertFalse(primaryUrl.contains("sid="))

        val intentUrl = "intent://in.bookmyshow.com/movies/ene-repeat/ET00506990#Intent;scheme=https;package=com.bt.bms;S.browser_fallback_url=https%3A%2F%2Fin.bookmyshow.com%2Fmovies%2Fhyderabad%2Fene-repeat%2FET00506990;end"
        assertEquals(
            "https://in.bookmyshow.com/movies/hyderabad/ene-repeat/ET00506990",
            BmsWebViewRelay.extractIntentFallbackUrl(intentUrl)
        )

        val synopsisSnippet = """
            "meta":{"title":"Avengers: Doomsday","subtitle":"Select language and format","options":[{"language":"English","formats":[{"dimension":"MS - Infinity Vision","eventCode":"ET00526287","refEventCode":"ET00526287"},{"dimension":"MS-Infinity Vsn 3d","eventCode":"ET00526306","refEventCode":"ET00526306"}]},{"language":"Tamil","formats":[{"dimension":"MS-Infinity Vsn 3d","eventCode":"ET00526312","refEventCode":"ET00526312"}]}]},"analytics":{"screen_name":"movie_synopsis","event_name":"synopsis_book_clicked"}
        """.trimIndent()
        assertEquals(
            listOf("ET00526287", "ET00526306", "ET00526312"),
            BmsWebViewRelay.extractBookTicketsEventCodes(synopsisSnippet)
        )
    }
}
