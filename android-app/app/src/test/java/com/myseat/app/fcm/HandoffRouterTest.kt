package com.myseat.app.fcm

import com.myseat.app.data.BackendApiClient
import com.myseat.app.model.HandoffInfo
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class HandoffRouterTest {

    @Test
    fun buildBmsSeatLayoutUrl_formatsExpectedUrlAndRejectsBlankFields() {
        val handoff = HandoffInfo(
            bmsEventCode = "ET00506990",
            bmsVenueCode = "ACAS",
            bmsSessionId = "40654",
            bmsDateCode = "20261128"
        )
        assertEquals(
            "https://in.bookmyshow.com/seat-layout/ET00506990/ACAS/40654/20261128",
            HandoffRouter.buildBmsSeatLayoutUrl(handoff)
        )

        assertNull(HandoffRouter.buildBmsSeatLayoutUrl(handoff.copy(bmsSessionId = "")))
        assertNull(HandoffRouter.buildBmsSeatLayoutUrl(handoff.copy(bmsVenueCode = "  ")))
    }

    @Test
    fun buildDistrictChromeSeatLayoutUrl_enforcesUppercaseMoviesTypeAndEncodesEncSessionId() {
        val handoff = HandoffInfo(
            districtFrmtId = "Sv5grplFiK",
            districtContentId = "203295",
            districtEncSessionId = "abc+123/xyz=="
        )
        val url = HandoffRouter.buildDistrictChromeSeatLayoutUrl(handoff)

        assertEquals(
            "https://www.district.in/movies/seat-layout/Sv5grplFiK" +
                "?encsessionid=abc%2B123%2Fxyz%3D%3D" +
                "&freeseating=false&fromsessions=true&type=MOVIES&contentid=203295",
            url
        )
        assertTrue(url!!.contains("type=MOVIES"))
        assertNull(HandoffRouter.buildDistrictChromeSeatLayoutUrl(handoff.copy(districtEncSessionId = "")))
    }

    @Test
    fun buildDistrictAppMovieUrl_handlesDefaultCityAndMvPrefix() {
        assertEquals(
            "https://www.district.in/movies/movie-tickets-in-hyderabad-MV203295",
            HandoffRouter.buildDistrictAppMovieUrl("", "203295")
        )
        assertEquals(
            "https://www.district.in/movies/movie-tickets-in-bengaluru-MV203295",
            HandoffRouter.buildDistrictAppMovieUrl("bengaluru", "MV203295")
        )
        assertNull(HandoffRouter.buildDistrictAppMovieUrl("hyderabad", " "))
    }

    @Test
    fun extractFirstUrl_parsesRealBmsAndDistrictSharePayloads() {
        val bmsShare = "Check out ENE Repeat on BookMyShow! https://bookmy.show/o/abc123XYZ."
        assertEquals(
            "https://bookmy.show/o/abc123XYZ",
            BackendApiClient.extractFirstUrl(bmsShare)
        )

        val districtShare = """
            Book tickets for Avatar on District!
            https://link.district.in/d/xyz789?utm_source=share&city=hyderabad
            Download now!
        """.trimIndent()
        assertEquals(
            "https://link.district.in/d/xyz789?utm_source=share&city=hyderabad",
            BackendApiClient.extractFirstUrl(districtShare)
        )

        assertNull(BackendApiClient.extractFirstUrl("No link here at all"))
    }
}
