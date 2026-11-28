package com.myseat.app.ui.preview

import com.myseat.app.model.CityDTO
import com.myseat.app.model.DiscoveredMovieDTO
import com.myseat.app.model.DiscoveredShowtimeDTO
import com.myseat.app.model.HandoffInfo
import com.myseat.app.model.MatchedBlock
import com.myseat.app.model.NormalizedSeatMap
import com.myseat.app.model.ProviderHealthDTO
import com.myseat.app.model.SeatCell
import com.myseat.app.model.SeatRow
import com.myseat.app.model.SeatRules
import com.myseat.app.model.SeatState
import com.myseat.app.model.WatchDTO

object PreviewFixtures {
    const val previewNowMs = 1_764_331_200_000L

    val presetCities = listOf(
        CityDTO(id = 12, name = "Hyderabad", slug = "hyderabad", regionCode = "HYD"),
        CityDTO(id = 34, name = "Chennai", slug = "chennai", regionCode = "CHEN")
    )

    val sampleWatches = listOf(
        WatchDTO(
            id = "w_ene_amb_1920",
            showId = "bms_410291",
            provider = "bms",
            movieGroupKey = "ENE Repeat|Hyderabad",
            movieTitle = "ENE Repeat",
            city = "Hyderabad",
            citySlug = "hyderabad",
            venueName = "AMB Cinemas: Gachibowli",
            venueCode = "AMBC",
            sessionId = "410291",
            showTimeMs = previewNowMs + 2_100_000L,
            showTimeIst = "07:20 PM",
            format = "2D",
            language = "Telugu",
            rules = SeatRules(minAdjacent = 2, skipFrontRows = 2, bestsellerOnly = false),
            status = "ACTIVE",
            displayState = "SEATS_OPEN",
            priority = true,
            freeSeatCount = 14,
            baselineCaptured = true,
            notifiedSeatKeys = listOf("GOLD|H|11", "GOLD|H|12"),
            matchedBlocks = listOf(
                MatchedBlock(
                    key = "GOLD|H|11-12",
                    areaLabel = "GOLD",
                    rowLabel = "H",
                    seats = listOf("11", "12"),
                    seatCount = 2,
                    hasBestseller = true,
                    price = 295.0
                ),
                MatchedBlock(
                    key = "GOLD|J|5-6",
                    areaLabel = "GOLD",
                    rowLabel = "J",
                    seats = listOf("5", "6"),
                    seatCount = 2,
                    hasBestseller = false,
                    price = 295.0
                )
            ),
            matchSummary = "14 free · Match: Row H (11-12), Row J (5-6)",
            lastCheckedMs = previewNowMs - 11_000L,
            lastHttpStatus = 200,
            handoff = HandoffInfo(
                bmsEventCode = "ET00412345",
                bmsVenueCode = "AMBC",
                bmsSessionId = "410291",
                bmsDateCode = "20261128"
            )
        ),
        WatchDTO(
            id = "w_ene_prasads_2015",
            showId = "district_1041684",
            provider = "district",
            movieGroupKey = "ENE Repeat|Hyderabad",
            movieTitle = "ENE Repeat",
            city = "Hyderabad",
            citySlug = "hyderabad",
            venueName = "Prasads Multiplex",
            venueCode = "PRASADS",
            sessionId = "1041684",
            showTimeMs = previewNowMs + 5_400_000L,
            showTimeIst = "08:15 PM",
            format = "PCX",
            language = "Telugu",
            rules = SeatRules(minAdjacent = 2, skipFrontRows = 2, bestsellerOnly = true),
            status = "ACTIVE",
            displayState = "WATCHING",
            priority = false,
            freeSeatCount = 3,
            matchSummary = "",
            lastCheckedMs = previewNowMs - 24_000L,
            lastHttpStatus = 200,
            handoff = HandoffInfo(
                districtFrmtId = "FRMT9981",
                districtContentId = "182041",
                districtEncSessionId = "enc_1041684"
            )
        ),
        WatchDTO(
            id = "w_ene_aaa_2230",
            showId = "bms_410388",
            provider = "bms",
            movieGroupKey = "ENE Repeat|Hyderabad",
            movieTitle = "ENE Repeat",
            city = "Hyderabad",
            citySlug = "hyderabad",
            venueName = "AAA Cinemas: Ameerpet",
            venueCode = "AAAC",
            sessionId = "410388",
            showTimeMs = previewNowMs + 13_500_000L,
            showTimeIst = "10:30 PM",
            format = "BARCO 4K",
            language = "Telugu",
            rules = SeatRules(minAdjacent = 3, skipFrontRows = 3, bestsellerOnly = false),
            status = "ACTIVE",
            displayState = "RETRYING",
            priority = false,
            freeSeatCount = 0,
            lastCheckedMs = previewNowMs - 48_000L,
            lastHttpStatus = 429,
            lastError = "Rate limited (429), backing off 30s",
            consecutiveFailures = 2
        ),
        WatchDTO(
            id = "w_ene_amb_1600",
            showId = "district_1041510",
            provider = "district",
            movieGroupKey = "ENE Repeat|Hyderabad",
            movieTitle = "ENE Repeat",
            city = "Hyderabad",
            citySlug = "hyderabad",
            venueName = "AMB Cinemas: Gachibowli",
            venueCode = "AMBC",
            sessionId = "1041510",
            showTimeMs = previewNowMs - 1_800_000L,
            showTimeIst = "04:00 PM",
            format = "Dolby Atmos",
            language = "Telugu",
            rules = SeatRules(minAdjacent = 2, skipFrontRows = 2, bestsellerOnly = false),
            status = "ENDED",
            displayState = "ENDED",
            freeSeatCount = 1,
            lastCheckedMs = previewNowMs - 1_805_000L,
            lastHttpStatus = 200
        ),
        WatchDTO(
            id = "w_devara_prasads_2145",
            showId = "bms_418902",
            provider = "bms",
            movieGroupKey = "Kalki 2898 AD|Hyderabad",
            movieTitle = "Kalki 2898 AD",
            city = "Hyderabad",
            citySlug = "hyderabad",
            venueName = "Prasads Multiplex",
            venueCode = "PRASADS",
            sessionId = "418902",
            showTimeMs = previewNowMs + 9_900_000L,
            showTimeIst = "09:45 PM",
            format = "IMAX 2D",
            language = "Telugu",
            rules = SeatRules(minAdjacent = 2, skipFrontRows = 3, bestsellerOnly = false),
            status = "ACTIVE",
            displayState = "FAILED",
            priority = true,
            freeSeatCount = 0,
            lastCheckedMs = previewNowMs - 180_000L,
            lastHttpStatus = 403,
            lastError = "4 consecutive failures (HTTP 403 WAF)",
            consecutiveFailures = 4
        ),
        WatchDTO(
            id = "w_kalki_aaa_1810",
            showId = "district_1049201",
            provider = "district",
            movieGroupKey = "Kalki 2898 AD|Hyderabad",
            movieTitle = "Kalki 2898 AD",
            city = "Hyderabad",
            citySlug = "hyderabad",
            venueName = "AAA Cinemas: Ameerpet",
            venueCode = "AAAC",
            sessionId = "1049201",
            showTimeMs = previewNowMs + 3_000_000L,
            showTimeIst = "06:10 PM",
            format = "EPIQ",
            language = "Telugu",
            rules = SeatRules(minAdjacent = 4, skipFrontRows = 2, bestsellerOnly = true),
            status = "PAUSED",
            displayState = "PAUSED",
            freeSeatCount = 5,
            lastCheckedMs = previewNowMs - 420_000L,
            lastHttpStatus = 200
        )
    )

    val sampleProviders: Map<String, ProviderHealthDTO> = mapOf(
        "bms" to ProviderHealthDTO(
            provider = "bms",
            throttleMultiplier = 1.0,
            cooldownUntilMs = 0L,
            lastHttpStatus = 200,
            lastSuccessMs = previewNowMs - 11_000L,
            lastError = "",
            tokensRemaining = 16.5,
            rateLimitPerMin = 18,
            hasCookieOverride = false,
            recentStatuses = listOf(200, 200, 200, 200, 200)
        ),
        "district" to ProviderHealthDTO(
            provider = "district",
            throttleMultiplier = 1.0,
            cooldownUntilMs = 0L,
            lastHttpStatus = 200,
            lastSuccessMs = previewNowMs - 24_000L,
            lastError = "",
            tokensRemaining = 0.0,
            rateLimitPerMin = 0,
            hasCookieOverride = false,
            recentStatuses = listOf(200, 200, 200)
        )
    )

    val sampleProvidersCooldown: Map<String, ProviderHealthDTO> = mapOf(
        "bms" to ProviderHealthDTO(
            provider = "bms",
            throttleMultiplier = 2.5,
            cooldownUntilMs = previewNowMs + 2_538_000L,
            lastHttpStatus = 429,
            lastSuccessMs = previewNowMs - 1_060_000L,
            lastError = "HTTP 429 Retry-After: 3540s",
            tokensRemaining = 0.0,
            rateLimitPerMin = 18,
            hasCookieOverride = true,
            recentStatuses = listOf(200, 200, 429, 429, 429)
        ),
        "district" to ProviderHealthDTO(
            provider = "district",
            throttleMultiplier = 1.0,
            cooldownUntilMs = 0L,
            lastHttpStatus = 200,
            lastSuccessMs = previewNowMs - 8_000L,
            lastError = "",
            tokensRemaining = 0.0,
            rateLimitPerMin = 0,
            hasCookieOverride = false,
            recentStatuses = listOf(200, 200, 200)
        )
    )

    private fun buildRowCells(
        freeCols: Set<Int> = emptySet(),
        bestsellerCols: Set<Int> = emptySet(),
        gangwayCols: Set<Int> = setOf(7, 8)
    ): List<SeatCell> {
        // 16 columns total (1..6, aisle 7-8, 9..16)
        return (1..16).map { col ->
            if (col in gangwayCols) {
                SeatCell(
                    columnIndex = col,
                    displayNumber = "",
                    state = SeatState.GANGWAY,
                    isBestseller = false
                )
            } else {
                val seatNum = if (col > 8) (col - 2).toString() else col.toString()
                SeatCell(
                    columnIndex = col,
                    displayNumber = seatNum,
                    state = if (col in freeCols) SeatState.FREE else SeatState.SOLD,
                    isBestseller = col in bestsellerCols
                )
            }
        }
    }

    // Back-of-hall first: SEMI RECLINERS A (screenRowIndex 11) down to GOLD L (screenRowIndex 0).
    // Row H matched (seats 11-12 -> cols 13-14), Row J matched (seats 5-6 -> cols 5-6),
    // Rows K & L (screenRowIndex 1 & 0) are skipped when skipFrontRows = 2.
    val sampleSeatMap = NormalizedSeatMap(
        rows = listOf(
            SeatRow(
                areaLabel = "SEMI RECLINERS",
                rowLabel = "A",
                screenRowIndex = 11,
                aisleGapAfter = true,
                price = 350.0,
                cells = buildRowCells(freeCols = setOf(2, 15), bestsellerCols = setOf(15))
            ),
            SeatRow(
                areaLabel = "GOLD",
                rowLabel = "B",
                screenRowIndex = 10,
                aisleGapAfter = false,
                price = 295.0,
                cells = buildRowCells(freeCols = emptySet())
            ),
            SeatRow(
                areaLabel = "GOLD",
                rowLabel = "C",
                screenRowIndex = 9,
                aisleGapAfter = false,
                price = 295.0,
                cells = buildRowCells(freeCols = setOf(10))
            ),
            SeatRow(
                areaLabel = "GOLD",
                rowLabel = "D",
                screenRowIndex = 8,
                aisleGapAfter = false,
                price = 295.0,
                cells = buildRowCells(freeCols = setOf(4, 12), bestsellerCols = setOf(12))
            ),
            SeatRow(
                areaLabel = "GOLD",
                rowLabel = "E",
                screenRowIndex = 7,
                aisleGapAfter = true,
                price = 295.0,
                cells = buildRowCells(freeCols = emptySet())
            ),
            SeatRow(
                areaLabel = "GOLD",
                rowLabel = "F",
                screenRowIndex = 6,
                aisleGapAfter = false,
                price = 295.0,
                cells = buildRowCells(freeCols = setOf(16))
            ),
            SeatRow(
                areaLabel = "GOLD",
                rowLabel = "G",
                screenRowIndex = 5,
                aisleGapAfter = false,
                price = 295.0,
                cells = buildRowCells(freeCols = setOf(1, 9))
            ),
            SeatRow(
                areaLabel = "GOLD",
                rowLabel = "H",
                screenRowIndex = 4,
                aisleGapAfter = false,
                price = 295.0,
                // Seats 11 & 12 are at columnIndex 13 & 14
                cells = buildRowCells(freeCols = setOf(13, 14), bestsellerCols = setOf(13))
            ),
            SeatRow(
                areaLabel = "GOLD",
                rowLabel = "I",
                screenRowIndex = 3,
                aisleGapAfter = false,
                price = 295.0,
                cells = buildRowCells(freeCols = setOf(11))
            ),
            SeatRow(
                areaLabel = "GOLD",
                rowLabel = "J",
                screenRowIndex = 2,
                aisleGapAfter = false,
                price = 295.0,
                // Seats 5 & 6 are at columnIndex 5 & 6
                cells = buildRowCells(freeCols = setOf(5, 6), bestsellerCols = setOf(6))
            ),
            SeatRow(
                areaLabel = "GOLD",
                rowLabel = "K",
                screenRowIndex = 1,
                aisleGapAfter = false,
                price = 295.0,
                // Skipped front row even though seats 3,4,5 are free
                cells = buildRowCells(freeCols = setOf(3, 4, 5))
            ),
            SeatRow(
                areaLabel = "GOLD",
                rowLabel = "L",
                screenRowIndex = 0,
                aisleGapAfter = false,
                price = 295.0,
                cells = buildRowCells(freeCols = setOf(1, 2, 15, 16))
            )
        ),
        maxColumns = 16,
        hasUnknownStatuses = false,
        fetchedAtMs = previewNowMs - 11_000L
    )

    val sampleMovies = listOf(
        DiscoveredMovieDTO(
            provider = "bms",
            movieId = "ET00412345",
            title = "ENE Repeat",
            language = "Telugu",
            genre = "Comedy / Drama",
            format = "2D, Dolby Atmos"
        ),
        DiscoveredMovieDTO(
            provider = "bms",
            movieId = "ET00352941",
            title = "Kalki 2898 AD",
            language = "Telugu, Hindi",
            genre = "Sci-Fi / Action",
            format = "IMAX 2D, 3D, EPIQ"
        ),
        DiscoveredMovieDTO(
            provider = "bms",
            movieId = "ET00419900",
            title = "Interstellar (Re-Release)",
            language = "English",
            genre = "Sci-Fi / Adventure",
            format = "IMAX 2D"
        ),
        DiscoveredMovieDTO(
            provider = "bms",
            movieId = "ET00420012",
            title = "Lucky Baskhar",
            language = "Telugu",
            genre = "Thriller / Drama",
            format = "2D"
        )
    )

    val sampleShowtimes = listOf(
        DiscoveredShowtimeDTO(
            provider = "bms",
            movieTitle = "ENE Repeat",
            movieId = "ET00412345",
            city = "Hyderabad",
            citySlug = "hyderabad",
            regionCode = "HYD",
            venueName = "AMB Cinemas: Gachibowli",
            venueCode = "AMBC",
            sessionId = "410291",
            showTimeMs = previewNowMs + 2_100_000L,
            showTimeIst = "07:20 PM",
            showDate = "2026-11-28",
            dateCode = "20261128",
            format = "BARCO 4K",
            language = "Telugu"
        ),
        DiscoveredShowtimeDTO(
            provider = "bms",
            movieTitle = "ENE Repeat",
            movieId = "ET00412345",
            city = "Hyderabad",
            citySlug = "hyderabad",
            regionCode = "HYD",
            venueName = "AMB Cinemas: Gachibowli",
            venueCode = "AMBC",
            sessionId = "410315",
            showTimeMs = previewNowMs + 12_600_000L,
            showTimeIst = "10:15 PM",
            showDate = "2026-11-28",
            dateCode = "20261128",
            format = "Dolby Atmos",
            language = "Telugu"
        ),
        DiscoveredShowtimeDTO(
            provider = "bms",
            movieTitle = "ENE Repeat",
            movieId = "ET00412345",
            city = "Hyderabad",
            citySlug = "hyderabad",
            regionCode = "HYD",
            venueName = "Prasads Multiplex",
            venueCode = "PRASADS",
            sessionId = "410420",
            showTimeMs = previewNowMs + 5_400_000L,
            showTimeIst = "08:15 PM",
            showDate = "2026-11-28",
            dateCode = "20261128",
            format = "PCX",
            language = "Telugu"
        ),
        DiscoveredShowtimeDTO(
            provider = "bms",
            movieTitle = "ENE Repeat",
            movieId = "ET00412345",
            city = "Hyderabad",
            citySlug = "hyderabad",
            regionCode = "HYD",
            venueName = "AAA Cinemas: Ameerpet",
            venueCode = "AAAC",
            sessionId = "410388",
            showTimeMs = previewNowMs + 13_500_000L,
            showTimeIst = "10:30 PM",
            showDate = "2026-11-28",
            dateCode = "20261128",
            format = "LED Screen",
            language = "Telugu"
        )
    )
}
