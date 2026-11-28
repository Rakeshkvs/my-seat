package com.myseat.app

import com.myseat.app.model.ChildFormatDTO
import com.myseat.app.model.CinemaDTO
import com.myseat.app.model.CityDTO
import com.myseat.app.model.DiscoverCinemasResponse
import com.myseat.app.model.DiscoveredMovieDTO
import com.myseat.app.model.DiscoveredShowtimeDTO
import com.myseat.app.model.MatchedBlock
import com.myseat.app.model.ShowtimeWatchDTO
import com.myseat.app.model.ShowtimesResponse
import com.myseat.app.model.WatchDTO
import com.myseat.app.ui.filterPickerCities
import com.myseat.app.ui.formatChipLabel
import com.myseat.app.ui.formatMatchedBlockSummary
import com.myseat.app.ui.normalizeTheaterFavoriteKey
import com.myseat.app.ui.preview.PreviewFixtures
import com.myseat.app.ui.showtimeFormatKey
import com.myseat.app.ui.sortFavoriteTheatersFirst
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AppStateHelpersTest {

    @Test
    fun bmsUrlClassificationDetectsShortAndFullLinks() {
        assertTrue(AppState.isBmsUrl("https://bookmy.show/o/abc123"))
        assertTrue(AppState.isBmsUrl("https://in.bookmyshow.com/movies/hyderabad/ene/ET00506990"))
        assertFalse(AppState.isBmsUrl("https://www.district.in/movies/ene-MV203295"))

        assertTrue(AppState.isBmsShortUrl("https://bookmy.show/o/abc123"))
        assertFalse(AppState.isBmsShortUrl("https://in.bookmyshow.com/movies/hyderabad/ene/ET00506990"))
    }

    @Test
    fun filterShowsByDateMatchesCompactOrIsoDatesWithFallback() {
        val shows = listOf(
            DiscoveredShowtimeDTO(provider = "bms", sessionId = "1", dateCode = "20261128", showDate = "2026-11-28"),
            DiscoveredShowtimeDTO(provider = "bms", sessionId = "2", dateCode = "20261129", showDate = "2026-11-29")
        )
        val filtered = AppState.filterShowsByDateIfPresent(shows, "20261128")
        assertEquals(listOf("1"), filtered.map { it.sessionId })

        val isoFiltered = AppState.filterShowsByDateIfPresent(shows, "2026-11-29")
        assertEquals(listOf("2"), isoFiltered.map { it.sessionId })

        val fallback = AppState.filterShowsByDateIfPresent(shows, "20261130")
        assertTrue(fallback.isEmpty())

        val noDateMetadata = listOf(
            DiscoveredShowtimeDTO(provider = "district", sessionId = "3", dateCode = "", showDate = "")
        )
        assertEquals(listOf("3"), AppState.filterShowsByDateIfPresent(noDateMetadata, "20261130").map { it.sessionId })
    }

    @Test
    fun mergeCityListsPreservesDistrictIdsAndBmsRegionCodes() {
        val bmsRegions = listOf(
            CityDTO(id = 0, name = "Pune", slug = "pune", regionCode = "PUNE"),
            CityDTO(id = 0, name = "Hyderabad", slug = "hyderabad", regionCode = "HYD"),
            CityDTO(id = 0, name = "Chennai", slug = "chennai", regionCode = "CHEN")
        )
        val districtCities = listOf(
            CityDTO(id = 34, name = "Chennai", slug = "chennai", regionCode = "")
        )
        val merged = AppState.mergeCityLists(emptyList(), bmsRegions + districtCities)
        assertEquals(listOf("hyderabad", "chennai"), merged.take(2).map { it.slug })

        val hyd = merged.first { it.slug == "hyderabad" }
        assertEquals(12, hyd.id)
        assertEquals("HYD", hyd.regionCode)

        val chennai = merged.first { it.slug == "chennai" }
        assertEquals(34, chennai.id)
        assertEquals("CHEN", chennai.regionCode)

        val pune = merged.first { it.slug == "pune" }
        assertEquals("PUNE", pune.regionCode)
    }

    @Test
    fun filterPickerCitiesShowsOnlyPrimaryAndSelectedWhenQueryBlankAndSearchesAllWhenTyped() {
        val allCities = PreviewFixtures.presetCities + listOf(
            CityDTO(id = 20, name = "Pune", slug = "pune", regionCode = "PUNE"),
            CityDTO(id = 1, name = "Mumbai", slug = "mumbai", regionCode = "MUMBAI")
        )
        val hyd = PreviewFixtures.presetCities.first()
        assertEquals(
            listOf("hyderabad", "chennai"),
            filterPickerCities(allCities, selectedCity = hyd, query = "").map { it.slug }
        )

        val pune = CityDTO(id = 20, name = "Pune", slug = "pune", regionCode = "PUNE")
        assertEquals(
            listOf("hyderabad", "chennai", "pune"),
            filterPickerCities(allCities, selectedCity = pune, query = "  ").map { it.slug }
        )

        assertEquals(
            listOf("mumbai"),
            filterPickerCities(allCities, selectedCity = hyd, query = "mum").map { it.slug }
        )
    }

    @Test
    fun bmsUrlDetectionHandlesUnencodedCharactersSafely() {
        val unencodedFull = "https://in.bookmyshow.com/movies/hyderabad/my movie [3D]/ET00506990"
        val unencodedShort = "https://bookmy.show/o/abc 123|share"
        val nonBmsUnencoded = "https://www.district.in/movies/my movie-MV203295"
        val evilRedirect = "https://evil.example.com/?next=bookmy.show"

        assertTrue(AppState.isBmsUrl(unencodedFull))
        assertFalse(AppState.isBmsShortUrl(unencodedFull))

        assertTrue(AppState.isBmsUrl(unencodedShort))
        assertTrue(AppState.isBmsShortUrl(unencodedShort))

        assertFalse(AppState.isBmsUrl(nonBmsUnencoded))
        assertFalse(AppState.isBmsShortUrl(nonBmsUnencoded))

        assertFalse(AppState.isBmsUrl(evilRedirect))
        assertFalse(AppState.isBmsShortUrl(evilRedirect))

        assertTrue(AppState.isAllowedShareUrl("https://www.district.in/movies/foo-MV123"))
        assertTrue(AppState.isAllowedShareUrl("https://bookmy.show/o/abc"))
        assertFalse(AppState.isAllowedShareUrl("http://169.254.169.254/x-CD1?district.in"))
        assertFalse(AppState.isAllowedShareUrl("https://evil.example/?u=district.in"))
        assertFalse(AppState.isAllowedShareUrl("http://in.bookmyshow.com/movies/hyderabad/x/ET1"))
    }

    @Test
    fun duplicateMovieAndDateListsProduceCollisionFreeKeysAndUniqueDates() {
        val movies = listOf(
            DiscoveredMovieDTO(provider = "bms", movieId = "ET001", title = "Dhurandhar", language = "Hindi", format = "2D"),
            DiscoveredMovieDTO(provider = "bms", movieId = "ET001", title = "Dhurandhar", language = "Hindi", format = "2D"),
            DiscoveredMovieDTO(provider = "bms", movieId = "ET001", title = "Dhurandhar", language = "Telugu", format = "3D")
        )
        val lazyKeys = movies.mapIndexed { idx, it ->
            "${it.provider}_${it.movieId}_${it.language}_${it.format}_$idx"
        }
        assertEquals(3, lazyKeys.distinct().size)

        val duplicateDates = listOf("20261129", "20261128", "20261128", "20261130", "20261129")
        val merged = AppState.mergeShowtimesResponses(
            responses = listOf(
                ShowtimesResponse(movieTitle = "Test", dates = duplicateDates, showtimes = emptyList())
            ),
            effectiveDate = "20261128"
        )
        assertEquals(listOf("20261128", "20261129", "20261130"), merged.dates)
    }

    @Test
    fun mergeShowtimesResponsesMergesChildFormatsAndDeduplicatesByVenueAndSession() {
        val respPrimary = ShowtimesResponse(
            movieTitle = "Avatar",
            dates = listOf("20261129", "20261128"),
            formats = listOf(
                ChildFormatDTO(eventCode = "ET001", language = "English", format = "2D"),
                ChildFormatDTO(eventCode = "ET002", language = "Telugu", format = "3D")
            ),
            showtimes = listOf(
                DiscoveredShowtimeDTO(
                    provider = "bms",
                    venueCode = "AMBC",
                    sessionId = "101",
                    dateCode = "20261128",
                    language = "English",
                    format = "2D"
                ),
                DiscoveredShowtimeDTO(
                    provider = "bms",
                    venueCode = "PRAS",
                    sessionId = "202",
                    dateCode = "20261129",
                    language = "English",
                    format = "2D"
                )
            )
        )
        val respChild = ShowtimesResponse(
            movieTitle = "Avatar",
            dates = listOf("20261130", "20261128"),
            showtimes = listOf(
                // Duplicate venueCode + sessionId should be deduplicated
                DiscoveredShowtimeDTO(
                    provider = "bms",
                    venueCode = "AMBC",
                    sessionId = "101",
                    dateCode = "20261128",
                    language = "English",
                    format = "2D"
                ),
                DiscoveredShowtimeDTO(
                    provider = "bms",
                    venueCode = "AMBC",
                    sessionId = "303",
                    dateCode = "20261128",
                    language = "Telugu",
                    format = "3D"
                )
            )
        )

        val merged = AppState.mergeShowtimesResponses(
            responses = listOf(respPrimary, respChild),
            effectiveDate = "20261128"
        )
        assertEquals("Avatar", merged.movieTitle)
        assertEquals(listOf("20261128", "20261129", "20261130"), merged.dates)
        assertEquals(listOf("101", "303"), merged.showtimes.map { it.sessionId })
        assertEquals(2, merged.formats.size)
        assertEquals("EN · 2D", formatChipLabel("English", "2D"))
        assertEquals("TE · 3D", formatChipLabel("Telugu", "3D"))
        assertEquals("ENGLISH|2D", showtimeFormatKey(merged.showtimes[0]))
    }

    @Test
    fun singleSeatMatchedBlockAndCrossCitySlugFormatCorrectly() {
        val singleSeat = MatchedBlock(rowLabel = "H", seats = listOf("5"), seatCount = 1)
        val multiSeat = MatchedBlock(rowLabel = "J", seats = listOf("11", "12"), seatCount = 2)
        assertEquals("Row H (5)", formatMatchedBlockSummary(singleSeat))
        assertEquals("Row J (11-12)", formatMatchedBlockSummary(multiSeat))

        val resolved = AppState.resolveCityFromSlug(
            citySlug = "chennai",
            fallbackCity = CityDTO(id = 12, name = "Hyderabad", slug = "hyderabad", regionCode = "HYD"),
            availableCities = listOf(
                CityDTO(id = 12, name = "Hyderabad", slug = "hyderabad", regionCode = "HYD"),
                CityDTO(id = 34, name = "Chennai", slug = "chennai", regionCode = "CHEN")
            )
        )
        assertEquals("Chennai", resolved.name)
        assertEquals("CHEN", resolved.regionCode)
    }

    @Test
    fun notifiedSeatKeysAndShowtimeWatchHelpersWorkWithPreviewFixtures() {
        val sampleWatch: WatchDTO = PreviewFixtures.sampleWatches.first()
        assertTrue(sampleWatch.baselineCaptured)
        assertEquals(setOf("GOLD|H|11", "GOLD|H|12"), sampleWatch.notifiedSeatKeys.toSet())

        val showtimeWatch = ShowtimeWatchDTO(
            id = "sw_preview",
            movieGroupKey = "ENE Repeat|Hyderabad",
            movieTitle = "ENE Repeat",
            movieId = "MV203295",
            city = "Hyderabad",
            venueCode = "AMBC",
            venueName = "AMB Cinemas: Gachibowli",
            showDate = "2026-11-28",
            knownSessionCount = 5,
            newShows = listOf("07:30 PM · 2D")
        )
        assertEquals("district", showtimeWatch.provider)
        assertEquals("ACTIVE", showtimeWatch.status)
        assertEquals(1, showtimeWatch.newShows.size)

        val cinemas = DiscoverCinemasResponse(
            cinemas = listOf(CinemaDTO(id = "AMBC", name = "AMB Cinemas", address = "Gachibowli"))
        )
        assertEquals(1, cinemas.cinemas.size)
        assertEquals("AMBC", cinemas.cinemas.first().id)
    }

    @Test
    fun sortFavoriteTheatersFirstPinsStarredCaseInsensitivelyAndPreservesRelativeOrder() {
        val entries = listOf(
            "PVR: Next Galleria" to 1,
            "AMB Cinemas: Gachibowli" to 2,
            "INOX: GVK One" to 3,
            "  Prasads Multiplex  " to 4,
            "Asian Cineplanet" to 5
        )
        val favorites = setOf("  amb cinemas: gachibowli ", "PRASADS MULTIPLEX")

        val sorted = sortFavoriteTheatersFirst(entries, favorites)

        assertEquals(
            listOf(
                "AMB Cinemas: Gachibowli" to 2,
                "  Prasads Multiplex  " to 4,
                "PVR: Next Galleria" to 1,
                "INOX: GVK One" to 3,
                "Asian Cineplanet" to 5
            ),
            sorted
        )
        assertEquals("amb cinemas: gachibowli", normalizeTheaterFavoriteKey("  AMB Cinemas: Gachibowli  "))
        assertEquals(entries, sortFavoriteTheatersFirst(entries, emptySet()))
    }
}
