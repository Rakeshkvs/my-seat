package com.myseat.app.model

import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ApiDtosTest {
    private val json = Json {
        ignoreUnknownKeys = true
        coerceInputValues = true
    }

    @Test
    fun decodesContractSamples() {
        val stateJson = """
            {
              "serverTimeMs": 1795869000000,
              "uptimeSec": 123,
              "watches": [
                {
                  "id": "w_123",
                  "showId": "bms:ACAS:40654",
                  "provider": "bms",
                  "movieGroupKey": "ene repeat|hyderabad",
                  "movieTitle": "ENE Repeat",
                  "city": "Hyderabad",
                  "citySlug": "hyderabad",
                  "venueName": "AAA Cinemas: Ameerpet",
                  "venueCode": "ACAS",
                  "sessionId": "40654",
                  "showTimeMs": 1795873800000,
                  "showTimeIst": "28 Nov, 07:20 PM",
                  "format": "2D",
                  "language": "Telugu",
                  "rules": { "minAdjacent": 2, "skipFrontRows": 2, "bestsellerOnly": false },
                  "status": "ACTIVE",
                  "displayState": "WATCHING",
                  "priority": false,
                  "freeSeatCount": 14,
                  "matchedBlocks": [
                    { "key": "GOLD|H|11-12", "areaLabel": "GOLD", "rowLabel": "H", "seats": ["11", "12"], "seatCount": 2, "hasBestseller": true, "price": 295.0 }
                  ],
                  "matchSummary": "14 free · Match: Row H (11-12)",
                  "lastCheckedMs": 1795869000000,
                  "lastHttpStatus": 200,
                  "lastError": "",
                  "consecutiveFailures": 0,
                  "hasUnknownStatuses": false,
                  "baselineCaptured": true,
                  "notifiedSeatKeys": ["GOLD|H|11", "GOLD|H|12"],
                  "handoff": {
                    "bmsEventCode": "ET00506990",
                    "bmsVenueCode": "ACAS",
                    "bmsSessionId": "40654",
                    "bmsDateCode": "20261128",
                    "districtFrmtId": "",
                    "districtContentId": "",
                    "districtEncSessionId": ""
                  }
                }
              ],
              "showtimeWatches": [
                {
                  "id": "sw_1",
                  "provider": "district",
                  "movieGroupKey": "ene repeat|hyderabad",
                  "movieTitle": "ENE Repeat",
                  "movieId": "MV203295",
                  "contentId": "182041",
                  "city": "Hyderabad",
                  "citySlug": "hyderabad",
                  "cityId": 12,
                  "venueCode": "AMBC",
                  "venueName": "AMB Cinemas: Gachibowli",
                  "showDate": "2026-11-28",
                  "knownSessionCount": 4,
                  "newShows": ["07:30 PM · 2D"],
                  "status": "ACTIVE",
                  "lastCheckedMs": 1795869000000,
                  "lastError": ""
                }
              ],
              "providers": {
                "bms": {
                  "provider": "bms",
                  "throttleMultiplier": 1.0,
                  "cooldownUntilMs": 0,
                  "lastHttpStatus": 200,
                  "lastSuccessMs": 1795869000000,
                  "lastError": "",
                  "tokensRemaining": 18.0,
                  "rateLimitPerMin": 18,
                  "hasCookieOverride": false,
                  "recentStatuses": [200, 200, 200]
                }
              }
            }
        """.trimIndent()

        val state = json.decodeFromString<StateResponse>(stateJson)
        assertEquals(1, state.watches.size)
        val watch = state.watches.first()
        assertEquals("w_123", watch.id)
        assertEquals("ET00506990", watch.handoff.bmsEventCode)
        assertEquals(1, watch.matchedBlocks.size)
        assertTrue(watch.matchedBlocks.first().hasBestseller)
        assertTrue(watch.baselineCaptured)
        assertEquals(listOf("GOLD|H|11", "GOLD|H|12"), watch.notifiedSeatKeys)
        assertEquals(1, state.showtimeWatches.size)
        val showtimeWatch = state.showtimeWatches.first()
        assertEquals("sw_1", showtimeWatch.id)
        assertEquals("AMBC", showtimeWatch.venueCode)
        assertEquals(4, showtimeWatch.knownSessionCount)
        assertEquals(listOf("07:30 PM · 2D"), showtimeWatch.newShows)
        assertEquals(18, state.providers["bms"]?.rateLimitPerMin)

        val cinemasJson = """
            {
              "cinemas": [
                { "id": "AMBC", "name": "AMB Cinemas: Gachibowli", "address": "Gachibowli, Hyderabad" },
                { "id": "PRASADS", "name": "Prasads Multiplex", "address": "Necklace Road, Hyderabad" }
              ]
            }
        """.trimIndent()
        val cinemasResp = json.decodeFromString<DiscoverCinemasResponse>(cinemasJson)
        assertEquals(2, cinemasResp.cinemas.size)
        assertEquals("AMBC", cinemasResp.cinemas[0].id)
        assertEquals("Prasads Multiplex", cinemasResp.cinemas[1].name)

        val createShowtimeReqJson = json.encodeToString(
            CreateShowtimeWatchRequest(
                provider = "district",
                movieTitle = "ENE Repeat",
                movieId = "MV203295",
                city = "Hyderabad",
                citySlug = "hyderabad",
                cityId = 12,
                venueCode = "*",
                venueName = "Any Theater",
                showDate = "2026-11-28",
                knownSessionIds = listOf("101", "102")
            )
        )
        assertTrue(createShowtimeReqJson.contains("\"venueCode\":\"*\""))
        assertTrue(createShowtimeReqJson.contains("\"knownSessionIds\":[\"101\",\"102\"]"))

        val seatMapJson = """
            {
              "watch": { "id": "w_123", "provider": "bms", "movieTitle": "ENE Repeat" },
              "seatMap": {
                "rows": [
                  {
                    "areaLabel": "GOLD",
                    "rowLabel": "H",
                    "screenRowIndex": 6,
                    "aisleGapAfter": false,
                    "price": 295.0,
                    "cells": [
                      { "columnIndex": 10, "displayNumber": "10", "state": "SOLD", "isBestseller": false },
                      { "columnIndex": 11, "displayNumber": "11", "state": "FREE", "isBestseller": true }
                    ]
                  }
                ],
                "maxColumns": 24,
                "hasUnknownStatuses": false,
                "unknownStatusCodes": [],
                "fetchedAtMs": 1795869000000
              }
            }
        """.trimIndent()

        val seatMapResp = json.decodeFromString<SeatMapResponse>(seatMapJson)
        assertEquals(SeatState.SOLD, seatMapResp.seatMap?.rows?.first()?.cells?.get(0)?.state)
        assertEquals(SeatState.FREE, seatMapResp.seatMap?.rows?.first()?.cells?.get(1)?.state)
        assertFalse(seatMapResp.seatMap?.hasUnknownStatuses ?: true)

        val patch = json.encodeToString(PatchWatchRequest(status = "PAUSED"))
        assertTrue(patch.contains("\"status\":\"PAUSED\""))
    }
}
