package com.myseat.app.model

import kotlinx.serialization.Serializable

@Serializable
enum class SeatState {
    FREE,
    SOLD,
    GANGWAY,
    UNAVAILABLE
}

@Serializable
data class SeatRules(
    val minAdjacent: Int = 2,
    val skipFrontRows: Int = 2,
    val bestsellerOnly: Boolean = false
)

@Serializable
data class MatchedBlock(
    val key: String = "",
    val areaLabel: String = "",
    val rowLabel: String = "",
    val seats: List<String> = emptyList(),
    val seatCount: Int = 0,
    val hasBestseller: Boolean = false,
    val price: Double = 0.0
)

@Serializable
data class SeatCell(
    val columnIndex: Int = 0,
    val displayNumber: String = "",
    val state: SeatState = SeatState.UNAVAILABLE,
    val isBestseller: Boolean = false
)

@Serializable
data class SeatRow(
    val areaLabel: String = "",
    val rowLabel: String = "",
    val screenRowIndex: Int = 0,
    val aisleGapAfter: Boolean = false,
    val price: Double = 0.0,
    val cells: List<SeatCell> = emptyList()
)

@Serializable
data class NormalizedSeatMap(
    val rows: List<SeatRow> = emptyList(),
    val maxColumns: Int = 0,
    val hasUnknownStatuses: Boolean = false,
    val unknownStatusCodes: List<String> = emptyList(),
    val fetchedAtMs: Long = 0L
)

@Serializable
data class HandoffInfo(
    val bmsEventCode: String = "",
    val bmsVenueCode: String = "",
    val bmsSessionId: String = "",
    val bmsDateCode: String = "",
    val districtFrmtId: String = "",
    val districtContentId: String = "",
    val districtEncSessionId: String = ""
)

@Serializable
data class WatchDTO(
    val id: String,
    val showId: String = "",
    val provider: String,
    val movieGroupKey: String = "",
    val movieTitle: String,
    val city: String = "",
    val citySlug: String = "",
    val venueName: String = "",
    val venueCode: String = "",
    val sessionId: String = "",
    val showTimeMs: Long = 0L,
    val showTimeIst: String = "",
    val format: String = "",
    val language: String = "",
    val rules: SeatRules = SeatRules(),
    val status: String = "ACTIVE",
    val displayState: String = "WATCHING",
    val priority: Boolean = false,
    val freeSeatCount: Int = 0,
    val matchedBlocks: List<MatchedBlock> = emptyList(),
    val matchSummary: String = "",
    val lastCheckedMs: Long = 0L,
    val lastHttpStatus: Int = 0,
    val lastError: String = "",
    val consecutiveFailures: Int = 0,
    val hasUnknownStatuses: Boolean = false,
    val baselineCaptured: Boolean = false,
    val notifiedSeatKeys: List<String> = emptyList(),
    val handoff: HandoffInfo = HandoffInfo()
)

@Serializable
data class ProviderHealthDTO(
    val provider: String,
    val throttleMultiplier: Double = 1.0,
    val cooldownUntilMs: Long = 0L,
    val lastHttpStatus: Int = 0,
    val lastSuccessMs: Long = 0L,
    val lastError: String = "",
    val tokensRemaining: Double = 0.0,
    val rateLimitPerMin: Int = 0,
    val hasCookieOverride: Boolean = false,
    val recentStatuses: List<Int> = emptyList()
)

@Serializable
data class DiscoveredMovieDTO(
    val provider: String,
    val movieId: String,
    val contentId: String = "",
    val title: String,
    val language: String = "",
    val genre: String = "",
    val format: String = "",
    val posterUrl: String = "",
    val ctaUrl: String = ""
)

@Serializable
data class DiscoveredShowtimeDTO(
    val provider: String,
    val movieTitle: String = "",
    val movieId: String = "",
    val contentId: String = "",
    val city: String = "",
    val citySlug: String = "",
    val cityId: Int = 0,
    val regionCode: String = "",
    val venueName: String = "",
    val venueCode: String = "",
    val sessionId: String = "",
    val providerId: String = "",
    val movieCode: String = "",
    val formatCode: String = "",
    val encSessionId: String = "",
    val showTimeMs: Long = 0L,
    val showTimeIst: String = "",
    val showDate: String = "",
    val dateCode: String = "",
    val format: String = "",
    val language: String = "",
    val screenNote: String = "",
    val areaPrices: Map<String, Double> = emptyMap()
)

@Serializable
data class CityDTO(
    val id: Int = 0,
    val name: String,
    val slug: String,
    val regionCode: String = ""
)

@Serializable
data class HealthResponse(
    val ok: Boolean = false,
    val uptimeSec: Long = 0L
)

@Serializable
data class OkResponse(
    val ok: Boolean = false
)

@Serializable
data class DeviceTokenRequest(
    val token: String
)

@Serializable
data class CinemaDTO(
    val id: String = "",
    val name: String = "",
    val address: String = ""
)

@Serializable
data class DiscoverCinemasResponse(
    val cinemas: List<CinemaDTO> = emptyList()
)

@Serializable
data class ShowtimeWatchDTO(
    val id: String,
    val provider: String = "district",
    val movieGroupKey: String = "",
    val movieTitle: String = "",
    val movieId: String = "",
    val contentId: String = "",
    val city: String = "",
    val citySlug: String = "",
    val cityId: Int = 0,
    val venueCode: String = "",
    val venueName: String = "",
    val showDate: String = "",
    val knownSessionCount: Int = 0,
    val newShows: List<String> = emptyList(),
    val status: String = "ACTIVE",
    val lastCheckedMs: Long = 0L,
    val lastError: String = ""
)

@Serializable
data class CreateShowtimeWatchRequest(
    val provider: String,
    val movieTitle: String,
    val movieId: String,
    val contentId: String = "",
    val city: String,
    val citySlug: String,
    val cityId: Int,
    val venueCode: String,
    val venueName: String,
    val showDate: String,
    val knownSessionIds: List<String> = emptyList()
)

@Serializable
data class ShowtimeWatchResponse(
    val watch: ShowtimeWatchDTO
)

@Serializable
data class StateResponse(
    val serverTimeMs: Long = 0L,
    val uptimeSec: Long = 0L,
    val watches: List<WatchDTO> = emptyList(),
    val showtimeWatches: List<ShowtimeWatchDTO> = emptyList(),
    val providers: Map<String, ProviderHealthDTO> = emptyMap()
)

@Serializable
data class CitiesResponse(
    val cities: List<CityDTO> = emptyList()
)

@Serializable
data class MoviesResponse(
    val movies: List<DiscoveredMovieDTO> = emptyList()
)

@Serializable
data class ChildFormatDTO(
    val eventCode: String = "",
    val language: String = "",
    val format: String = "",
    val title: String = ""
)

@Serializable
data class ShowtimesResponse(
    val movieTitle: String = "",
    val dates: List<String> = emptyList(),
    val showtimes: List<DiscoveredShowtimeDTO> = emptyList(),
    val formats: List<ChildFormatDTO> = emptyList()
)

@Serializable
data class BmsParseMoviesRequest(
    val pages: List<String>,
    val regionSlug: String
)

@Serializable
data class BmsParseMoviesResponse(
    val movies: List<DiscoveredMovieDTO> = emptyList(),
    val nextScrollId: String = "",
    val nextPageId: Int = 0
)

@Serializable
data class BmsParseShowtimesRequest(
    val kind: String,
    val rawJson: String,
    val city: String = "",
    val citySlug: String = "",
    val regionCode: String = ""
)

@Serializable
data class BmsParseRegionsRequest(
    val rawJson: String
)

@Serializable
data class ResolveShareRequest(
    val url: String,
    val city: String = "",
    val citySlug: String = "",
    val rawJson: String = ""
)

@Serializable
data class ResolveShareResponse(
    val provider: String = "",
    val kind: String = "",
    val movieTitle: String = "",
    val eventCode: String = "",
    val venueCode: String = "",
    val dateCode: String = "",
    val citySlug: String = "",
    val dates: List<String> = emptyList(),
    val showtimes: List<DiscoveredShowtimeDTO> = emptyList()
)

@Serializable
data class BulkWatchRequest(
    val shows: List<DiscoveredShowtimeDTO>,
    val rules: SeatRules,
    val priority: Boolean = false
)

@Serializable
data class BulkWatchResponse(
    val watches: List<WatchDTO> = emptyList()
)

@Serializable
data class PatchWatchRequest(
    val rules: SeatRules? = null,
    val status: String? = null,
    val priority: Boolean? = null
)

@Serializable
data class PatchWatchResponse(
    val watch: WatchDTO
)

@Serializable
data class StopAllResponse(
    val stoppedCount: Int = 0
)

@Serializable
data class SeatMapResponse(
    val watch: WatchDTO,
    val seatMap: NormalizedSeatMap? = null
)

@Serializable
data class CheckNowResponse(
    val watch: WatchDTO,
    val seatMap: NormalizedSeatMap? = null,
    val error: String = ""
)

@Serializable
data class CookieSettingsRequest(
    val provider: String,
    val cookie: String
)
