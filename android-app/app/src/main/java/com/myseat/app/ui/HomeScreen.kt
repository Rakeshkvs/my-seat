package com.myseat.app.ui

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Bolt
import androidx.compose.material.icons.filled.ConfirmationNumber
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.ErrorOutline
import androidx.compose.material.icons.filled.ExpandLess
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.filled.Movie
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.StopCircle
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import com.myseat.app.model.MatchedBlock
import com.myseat.app.model.ProviderHealthDTO
import com.myseat.app.model.SeatRules
import com.myseat.app.model.ShowtimeWatchDTO
import com.myseat.app.model.WatchDTO
import com.myseat.app.ui.preview.PreviewFixtures
import com.myseat.app.ui.theme.BmsAccent
import com.myseat.app.ui.theme.DistrictAccent
import com.myseat.app.ui.theme.MySeatTheme
import com.myseat.app.ui.theme.SeatBestsellerColor
import com.myseat.app.ui.theme.StatusEndedColor
import com.myseat.app.ui.theme.StatusFailedColor
import com.myseat.app.ui.theme.StatusOpenColor
import com.myseat.app.ui.theme.StatusPausedColor
import com.myseat.app.ui.theme.StatusRetryingColor
import com.myseat.app.ui.theme.StatusWatchingColor
import java.util.Locale

data class HomeUiState(
    val watches: List<WatchDTO> = emptyList(),
    val showtimeWatches: List<ShowtimeWatchDTO> = emptyList(),
    val providers: Map<String, ProviderHealthDTO> = emptyMap(),
    val backendConnected: Boolean = true,
    val backendLabel: String = "Oracle HYD",
    val isRefreshing: Boolean = false,
    val errorMessage: String = "",
    val nowMs: Long = System.currentTimeMillis()
)

private data class MovieGroup(
    val groupKey: String,
    val title: String,
    val city: String,
    val watches: List<WatchDTO>,
    val showtimeWatches: List<ShowtimeWatchDTO>
)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun HomeScreen(
    state: HomeUiState,
    onRefreshAll: () -> Unit,
    onOpenSettings: () -> Unit,
    onHealthPillClick: () -> Unit,
    onAddWatch: () -> Unit,
    onOpenWatchDetail: (String) -> Unit,
    onCheckNow: (String) -> Unit,
    onTogglePause: (WatchDTO) -> Unit,
    onRefreshMovieGroup: (String) -> Unit,
    onStopAllForMovie: (String) -> Unit,
    onCheckShowtimeWatchNow: (String) -> Unit = {},
    onDeleteShowtimeWatch: (String) -> Unit = {},
    modifier: Modifier = Modifier
) {
    val groups = remember(state.watches, state.showtimeWatches) {
        val groupedWatches = state.watches.groupBy {
            it.movieGroupKey.ifBlank { "${it.movieTitle}|${it.city}" }
        }
        val groupedShowtimeWatches = state.showtimeWatches.groupBy {
            it.movieGroupKey.ifBlank { "${it.movieTitle}|${it.city}" }
        }
        val allKeys = (groupedWatches.keys + groupedShowtimeWatches.keys).distinct()
        allKeys.map { key ->
            val seatList = groupedWatches[key].orEmpty()
            val showtimeList = groupedShowtimeWatches[key].orEmpty()
            val title = seatList.firstOrNull()?.movieTitle
                ?: showtimeList.firstOrNull()?.movieTitle.orEmpty()
            val city = seatList.firstOrNull()?.city
                ?: showtimeList.firstOrNull()?.city.orEmpty()
            MovieGroup(
                groupKey = key,
                title = title,
                city = city,
                watches = seatList,
                showtimeWatches = showtimeList
            )
        }
    }

    val expandedMap = remember { mutableStateMapOf<String, Boolean>() }
    var pendingStopGroup by remember { mutableStateOf<MovieGroup?>(null) }

    Scaffold(
        modifier = modifier,
        topBar = {
            TopAppBar(
                title = {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        Text(
                            text = "My Seat",
                            fontWeight = FontWeight.Bold,
                            maxLines = 1
                        )
                        BackendHealthPill(
                            connected = state.backendConnected,
                            backendLabel = state.backendLabel,
                            providers = state.providers,
                            nowMs = state.nowMs,
                            onClick = onHealthPillClick,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                    }
                },
                actions = {
                    IconButton(
                        onClick = onRefreshAll,
                        enabled = !state.isRefreshing
                    ) {
                        if (state.isRefreshing) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(20.dp),
                                strokeWidth = 2.dp
                            )
                        } else {
                            Icon(
                                imageVector = Icons.Filled.Refresh,
                                contentDescription = "Refresh all"
                            )
                        }
                    }
                    IconButton(onClick = onOpenSettings) {
                        Icon(
                            imageVector = Icons.Filled.Settings,
                            contentDescription = "Settings"
                        )
                    }
                },
                colors = TopAppBarDefaults.topAppBarColors(
                    containerColor = MaterialTheme.colorScheme.surface
                )
            )
        },
        floatingActionButton = {
            ExtendedFloatingActionButton(
                onClick = onAddWatch,
                icon = { Icon(Icons.Filled.Add, contentDescription = null) },
                text = { Text("Watch", fontWeight = FontWeight.SemiBold) }
            )
        }
    ) { innerPadding ->
        PullToRefreshBox(
            isRefreshing = state.isRefreshing,
            onRefresh = onRefreshAll,
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding)
        ) {
            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(
                    start = 16.dp,
                    end = 16.dp,
                    top = 12.dp,
                    bottom = 88.dp
                ),
                verticalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                if (!state.backendConnected || state.errorMessage.isNotBlank()) {
                    item(key = "error_banner") {
                        BackendErrorBanner(
                            message = state.errorMessage.ifBlank {
                                "Backend unreachable. Check server URL or network in Settings."
                            },
                            onRetry = onRefreshAll,
                            onOpenSettings = onOpenSettings
                        )
                    }
                }

                if (groups.isEmpty()) {
                    item(key = "empty_state") {
                        HomeEmptyState(onAddWatch = onAddWatch)
                    }
                } else {
                    items(groups, key = { it.groupKey }) { group ->
                        val isExpanded = expandedMap[group.groupKey] ?: true
                        MovieGroupCard(
                            group = group,
                            expanded = isExpanded,
                            nowMs = state.nowMs,
                            onToggleExpand = {
                                expandedMap[group.groupKey] = !isExpanded
                            },
                            onRefreshGroupClick = { onRefreshMovieGroup(group.groupKey) },
                            onStopAllClick = { pendingStopGroup = group },
                            onOpenWatchDetail = onOpenWatchDetail,
                            onCheckNow = onCheckNow,
                            onTogglePause = onTogglePause,
                            onCheckShowtimeWatchNow = onCheckShowtimeWatchNow,
                            onDeleteShowtimeWatch = onDeleteShowtimeWatch
                        )
                    }
                }
            }
        }
    }

    pendingStopGroup?.let { group ->
        AlertDialog(
            onDismissRequest = { pendingStopGroup = null },
            title = { Text("Got tickets?") },
            text = {
                Text("Delete all watches for \"${group.title}\"?")
            },
            confirmButton = {
                Button(
                    onClick = {
                        onStopAllForMovie(group.groupKey)
                        pendingStopGroup = null
                    },
                    colors = ButtonDefaults.buttonColors(
                        containerColor = MaterialTheme.colorScheme.error,
                        contentColor = MaterialTheme.colorScheme.onError
                    )
                ) {
                    Text("Delete all")
                }
            },
            dismissButton = {
                TextButton(onClick = { pendingStopGroup = null }) {
                    Text("Cancel")
                }
            }
        )
    }
}

@Composable
private fun BackendHealthPill(
    connected: Boolean,
    backendLabel: String,
    providers: Map<String, ProviderHealthDTO>,
    nowMs: Long,
    onClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    val bmsCooldown = providers["bms"]?.let { it.cooldownUntilMs > nowMs } == true
    val maxThrottle = providers.values.maxOfOrNull { it.throttleMultiplier } ?: 1.0

    val (dotColor, bgColor, text) = when {
        !connected -> Triple(
            StatusFailedColor,
            StatusFailedColor.copy(alpha = 0.16f),
            "Offline"
        )
        bmsCooldown -> Triple(
            StatusRetryingColor,
            StatusRetryingColor.copy(alpha = 0.16f),
            "BMS Cooldown"
        )
        maxThrottle > 1.05 -> Triple(
            StatusRetryingColor,
            StatusRetryingColor.copy(alpha = 0.16f),
            "$backendLabel · ${String.format(Locale.US, "%.1fx", maxThrottle)}"
        )
        else -> Triple(
            StatusOpenColor,
            StatusOpenColor.copy(alpha = 0.15f),
            "$backendLabel · ${String.format(Locale.US, "%.1fx", maxThrottle)}"
        )
    }

    Surface(
        onClick = onClick,
        shape = CircleShape,
        color = bgColor,
        border = BorderStroke(1.dp, dotColor.copy(alpha = 0.4f)),
        modifier = modifier
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Box(
                modifier = Modifier
                    .size(7.dp)
                    .clip(CircleShape)
                    .background(dotColor)
            )
            Text(
                text = text,
                style = MaterialTheme.typography.labelSmall,
                fontWeight = FontWeight.SemiBold,
                color = dotColor,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
        }
    }
}

@Composable
private fun BackendErrorBanner(
    message: String,
    onRetry: () -> Unit,
    onOpenSettings: () -> Unit
) {
    Surface(
        shape = RoundedCornerShape(14.dp),
        color = MaterialTheme.colorScheme.errorContainer.copy(alpha = 0.65f),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.error.copy(alpha = 0.45f)),
        modifier = Modifier.fillMaxWidth()
    ) {
        Row(
            modifier = Modifier.padding(12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            Icon(
                imageVector = Icons.Filled.ErrorOutline,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.error
            )
            Text(
                text = message,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onErrorContainer,
                modifier = Modifier.weight(1f)
            )
            TextButton(onClick = onRetry) {
                Text("Retry")
            }
            TextButton(onClick = onOpenSettings) {
                Text("Setup")
            }
        }
    }
}

@Composable
private fun MovieGroupCard(
    group: MovieGroup,
    expanded: Boolean,
    nowMs: Long,
    onToggleExpand: () -> Unit,
    onRefreshGroupClick: () -> Unit,
    onStopAllClick: () -> Unit,
    onOpenWatchDetail: (String) -> Unit,
    onCheckNow: (String) -> Unit,
    onTogglePause: (WatchDTO) -> Unit,
    onCheckShowtimeWatchNow: (String) -> Unit,
    onDeleteShowtimeWatch: (String) -> Unit
) {
    val activeSeatCount = group.watches.count { it.status == "ACTIVE" }
    val activeShowtimeCount = group.showtimeWatches.count { it.status == "ACTIVE" }
    val activeTotal = activeSeatCount + activeShowtimeCount
    val openCount = group.watches.count { it.displayState == "SEATS_OPEN" }
    val newShowHitCount = group.showtimeWatches.count { it.newShows.isNotEmpty() }
    val hasAnyWatches = group.watches.isNotEmpty() || group.showtimeWatches.isNotEmpty()

    val summaryText = buildString {
        if (group.city.isNotBlank()) {
            append(group.city)
            append(" — ")
        }
        if (activeTotal > 0) {
            append("$activeTotal active")
            if (openCount > 0) append(" · $openCount open")
            if (newShowHitCount > 0) append(" · $newShowHitCount new show")
        } else {
            val pausedCount = group.watches.count { it.status == "PAUSED" }
            if (pausedCount > 0) append("$pausedCount paused")
            else append("${group.watches.size + group.showtimeWatches.size} ended")
        }
    }

    Card(
        shape = RoundedCornerShape(16.dp),
        colors = CardDefaults.cardColors(
            containerColor = MaterialTheme.colorScheme.surfaceContainer
        ),
        border = BorderStroke(
            width = 1.dp,
            color = if (openCount > 0 || newShowHitCount > 0) StatusOpenColor.copy(alpha = 0.45f)
            else MaterialTheme.colorScheme.outlineVariant
        ),
        modifier = Modifier.fillMaxWidth()
    ) {
        Column {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clickable(onClick = onToggleExpand)
                    .padding(horizontal = 14.dp, vertical = 12.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Text(
                        text = group.title,
                        style = MaterialTheme.typography.titleMedium,
                        fontWeight = FontWeight.Bold,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f)
                    )
                    Icon(
                        imageVector = if (expanded) Icons.Filled.ExpandLess else Icons.Filled.ExpandMore,
                        contentDescription = if (expanded) "Collapse" else "Expand",
                        tint = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Text(
                        text = summaryText,
                        style = MaterialTheme.typography.bodySmall,
                        color = if (openCount > 0 || newShowHitCount > 0) StatusOpenColor
                        else MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f)
                    )
                    if (activeTotal > 0) {
                        IconButton(
                            onClick = onRefreshGroupClick,
                            modifier = Modifier.size(34.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Filled.Refresh,
                                contentDescription = "Refresh ${group.title}",
                                modifier = Modifier.size(18.dp),
                                tint = MaterialTheme.colorScheme.primary
                            )
                        }
                    }
                    if (hasAnyWatches) {
                        FilledTonalButton(
                            onClick = onStopAllClick,
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 6.dp),
                            colors = ButtonDefaults.filledTonalButtonColors(
                                containerColor = MaterialTheme.colorScheme.errorContainer.copy(alpha = 0.7f),
                                contentColor = MaterialTheme.colorScheme.onErrorContainer
                            ),
                            modifier = Modifier.height(34.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Filled.StopCircle,
                                contentDescription = null,
                                modifier = Modifier.size(16.dp)
                            )
                            Spacer(modifier = Modifier.width(4.dp))
                            Text(
                                text = "Got tickets — delete all",
                                style = MaterialTheme.typography.labelSmall,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1
                            )
                        }
                    }
                }
            }

            AnimatedVisibility(visible = expanded) {
                Column {
                    group.watches.forEach { watch ->
                        HorizontalDivider(
                            color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f)
                        )
                        WatchRowItem(
                            watch = watch,
                            nowMs = nowMs,
                            onClick = { onOpenWatchDetail(watch.id) },
                            onCheckNow = { onCheckNow(watch.id) },
                            onTogglePause = { onTogglePause(watch) }
                        )
                    }
                    group.showtimeWatches.forEach { showtimeWatch ->
                        HorizontalDivider(
                            color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f)
                        )
                        ShowtimeWatchRowItem(
                            watch = showtimeWatch,
                            nowMs = nowMs,
                            onCheckNow = { onCheckShowtimeWatchNow(showtimeWatch.id) },
                            onDelete = { onDeleteShowtimeWatch(showtimeWatch.id) }
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun ShowtimeWatchRowItem(
    watch: ShowtimeWatchDTO,
    nowMs: Long,
    onCheckNow: () -> Unit,
    onDelete: () -> Unit
) {
    val hasNewShows = watch.newShows.isNotEmpty()
    val hasError = watch.lastError.isNotBlank()
    val statusText = when {
        hasNewShows -> "New: ${watch.newShows.joinToString(", ")}"
        hasError -> watch.lastError
        else -> "Watching · ${watch.knownSessionCount} existing shows"
    }
    val statusColor = when {
        hasNewShows -> StatusOpenColor
        hasError -> StatusFailedColor
        else -> MaterialTheme.colorScheme.onSurfaceVariant
    }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 14.dp, vertical = 10.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Surface(
                shape = RoundedCornerShape(6.dp),
                color = DistrictAccent.copy(alpha = 0.18f),
                border = BorderStroke(1.dp, DistrictAccent.copy(alpha = 0.45f))
            ) {
                Text(
                    text = "New Shows",
                    style = MaterialTheme.typography.labelSmall,
                    fontWeight = FontWeight.Bold,
                    color = DistrictAccent,
                    modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.dp)
                )
            }
            Text(
                text = watch.venueName.ifBlank {
                    if (watch.venueCode == "*") "Any Theater" else watch.venueCode
                },
                style = MaterialTheme.typography.bodyMedium,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f)
            )
            if (watch.showDate.isNotBlank()) {
                InfoPill(text = formatDateChip(watch.showDate))
            }
        }

        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = statusText,
                    style = MaterialTheme.typography.bodySmall,
                    fontWeight = if (hasNewShows) FontWeight.SemiBold else FontWeight.Normal,
                    color = statusColor,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis
                )
                Text(
                    text = "Checked ${formatRelativeTime(watch.lastCheckedMs, nowMs)}",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }
            IconButton(
                onClick = onCheckNow,
                modifier = Modifier.size(36.dp)
            ) {
                Icon(
                    imageVector = Icons.Filled.Refresh,
                    contentDescription = "Check new shows now",
                    modifier = Modifier.size(18.dp),
                    tint = MaterialTheme.colorScheme.primary
                )
            }
            IconButton(
                onClick = onDelete,
                modifier = Modifier.size(36.dp)
            ) {
                Icon(
                    imageVector = Icons.Filled.Delete,
                    contentDescription = "Delete new-show watch",
                    modifier = Modifier.size(18.dp),
                    tint = MaterialTheme.colorScheme.error
                )
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun WatchRowItem(
    watch: WatchDTO,
    nowMs: Long,
    onClick: () -> Unit,
    onCheckNow: () -> Unit,
    onTogglePause: () -> Unit
) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick)
            .padding(horizontal = 14.dp, vertical = 10.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            ProviderChip(provider = watch.provider)
            Text(
                text = watch.venueName,
                style = MaterialTheme.typography.bodyMedium,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f)
            )
            WatchStatusBadge(displayState = watch.displayState)
        }

        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalArrangement = Arrangement.spacedBy(4.dp)
        ) {
            InfoPill(
                text = buildString {
                    append(watch.showTimeIst.ifBlank { "TBD" })
                    if (watch.format.isNotBlank()) {
                        append(" · ")
                        append(watch.format)
                    }
                }
            )
            InfoPill(text = formatRulesPill(watch.rules))
            if (watch.priority && watch.provider.equals("bms", ignoreCase = true)) {
                Surface(
                    shape = RoundedCornerShape(6.dp),
                    color = SeatBestsellerColor.copy(alpha = 0.16f)
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(2.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Filled.Bolt,
                            contentDescription = "Priority",
                            tint = SeatBestsellerColor,
                            modifier = Modifier.size(12.dp)
                        )
                        Text(
                            text = "Priority",
                            style = MaterialTheme.typography.labelSmall,
                            color = SeatBestsellerColor
                        )
                    }
                }
            }
        }

        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically
        ) {
            val summaryColor = when (watch.displayState) {
                "SEATS_OPEN" -> StatusOpenColor
                "FAILED" -> StatusFailedColor
                "RETRYING" -> StatusRetryingColor
                else -> MaterialTheme.colorScheme.onSurfaceVariant
            }
            val summaryLabel = when {
                watch.matchSummary.isNotBlank() -> watch.matchSummary
                watch.lastError.isNotBlank() &&
                    (watch.displayState == "FAILED" || watch.displayState == "RETRYING") ->
                    watch.lastError
                watch.matchedBlocks.isNotEmpty() ->
                    "${watch.freeSeatCount} free · Match: " + watch.matchedBlocks.joinToString(", ") {
                        formatMatchedBlockSummary(it)
                    }
                watch.lastCheckedMs > 0L ->
                    "${watch.freeSeatCount} free · no match yet"
                else -> "Waiting for first poll"
            }

            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = summaryLabel,
                    style = MaterialTheme.typography.bodySmall,
                    fontWeight = if (watch.displayState == "SEATS_OPEN") FontWeight.SemiBold else FontWeight.Normal,
                    color = summaryColor,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
                Text(
                    text = "Checked ${formatRelativeTime(watch.lastCheckedMs, nowMs)}",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }

            if (watch.status != "ENDED") {
                IconButton(
                    onClick = onCheckNow,
                    modifier = Modifier.size(36.dp)
                ) {
                    Icon(
                        imageVector = Icons.Filled.Refresh,
                        contentDescription = "Check now",
                        modifier = Modifier.size(18.dp),
                        tint = MaterialTheme.colorScheme.primary
                    )
                }
                IconButton(
                    onClick = onTogglePause,
                    modifier = Modifier.size(36.dp)
                ) {
                    Icon(
                        imageVector = if (watch.status == "PAUSED") Icons.Filled.PlayArrow else Icons.Filled.Pause,
                        contentDescription = if (watch.status == "PAUSED") "Resume watch" else "Pause watch",
                        modifier = Modifier.size(18.dp),
                        tint = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
            }
        }
    }
}

@Composable
private fun HomeEmptyState(onAddWatch: () -> Unit) {
    Card(
        shape = RoundedCornerShape(18.dp),
        colors = CardDefaults.cardColors(
            containerColor = MaterialTheme.colorScheme.surfaceContainer
        ),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = Modifier
            .fillMaxWidth()
            .padding(top = 24.dp)
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(24.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            Surface(
                shape = CircleShape,
                color = MaterialTheme.colorScheme.primaryContainer,
                modifier = Modifier.size(56.dp)
            ) {
                Box(contentAlignment = Alignment.Center) {
                    Icon(
                        imageVector = Icons.Filled.ConfirmationNumber,
                        contentDescription = null,
                        tint = MaterialTheme.colorScheme.onPrimaryContainer,
                        modifier = Modifier.size(28.dp)
                    )
                }
            }
            Text(
                text = "No active seat watches",
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.Bold
            )
            Text(
                text = "Tap + Watch to browse movies and multi-select showtimes across BookMyShow and District, or tap Share inside either app and pick My Seat.",
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
            Spacer(modifier = Modifier.height(4.dp))
            FilledTonalButton(onClick = onAddWatch) {
                Icon(Icons.Filled.Movie, contentDescription = null, modifier = Modifier.size(18.dp))
                Spacer(modifier = Modifier.width(8.dp))
                Text("Browse Movies & Showtimes")
            }
        }
    }
}

@Composable
internal fun ProviderChip(provider: String, modifier: Modifier = Modifier) {
    val isBms = provider.equals("bms", ignoreCase = true)
    val accent = if (isBms) BmsAccent else DistrictAccent
    val label = if (isBms) "BMS" else "District"
    Surface(
        modifier = modifier,
        shape = RoundedCornerShape(6.dp),
        color = accent.copy(alpha = 0.18f),
        border = BorderStroke(1.dp, accent.copy(alpha = 0.45f))
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.labelSmall,
            fontWeight = FontWeight.Bold,
            color = accent,
            modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.dp)
        )
    }
}

@Composable
internal fun WatchStatusBadge(displayState: String, modifier: Modifier = Modifier) {
    val (label, color) = when (displayState.uppercase(Locale.US)) {
        "SEATS_OPEN" -> "Seats Open" to StatusOpenColor
        "WATCHING" -> "Watching" to StatusWatchingColor
        "RETRYING" -> "Retrying" to StatusRetryingColor
        "FAILED" -> "Failed" to StatusFailedColor
        "PAUSED" -> "Paused" to StatusPausedColor
        "ENDED" -> "Ended" to StatusEndedColor
        else -> displayState to StatusWatchingColor
    }
    Surface(
        modifier = modifier,
        shape = CircleShape,
        color = color.copy(alpha = 0.16f)
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.labelSmall,
            fontWeight = FontWeight.SemiBold,
            color = color,
            modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp)
        )
    }
}

@Composable
internal fun InfoPill(text: String, modifier: Modifier = Modifier) {
    Surface(
        modifier = modifier,
        shape = RoundedCornerShape(6.dp),
        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.7f)
    ) {
        Text(
            text = text,
            style = MaterialTheme.typography.labelSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.dp)
        )
    }
}

internal fun formatMatchedBlockSummary(block: MatchedBlock): String {
    val rowPrefix = if (block.rowLabel.startsWith("Row", ignoreCase = true) || block.rowLabel.isBlank()) {
        block.rowLabel
    } else {
        "Row ${block.rowLabel}"
    }
    val first = block.seats.firstOrNull().orEmpty()
    val last = block.seats.lastOrNull().orEmpty()
    val seatRange = when {
        first.isEmpty() -> ""
        first == last || block.seats.size <= 1 -> first
        else -> "$first-$last"
    }
    return if (seatRange.isEmpty()) rowPrefix else "$rowPrefix ($seatRange)"
}

internal fun formatRulesPill(rules: SeatRules): String = buildString {
    append("${rules.minAdjacent}+ · skip ${rules.skipFrontRows}")
    if (rules.bestsellerOnly) append(" · ★")
}

internal fun formatRelativeTime(timestampMs: Long, nowMs: Long): String {
    if (timestampMs <= 0L) return "never"
    val diffSec = ((nowMs - timestampMs) / 1000L).coerceAtLeast(0L)
    return when {
        diffSec < 5L -> "just now"
        diffSec < 60L -> "${diffSec}s ago"
        diffSec < 3600L -> "${diffSec / 60L}m ago"
        diffSec < 86_400L -> "${diffSec / 3600L}h ago"
        else -> "${diffSec / 86_400L}d ago"
    }
}

@Preview(showBackground = true)
@Composable
private fun HomeScreenPopulatedPreview() {
    MySeatTheme {
        HomeScreen(
            state = HomeUiState(
                watches = PreviewFixtures.sampleWatches,
                providers = PreviewFixtures.sampleProviders,
                backendConnected = true,
                backendLabel = "Oracle HYD",
                nowMs = PreviewFixtures.previewNowMs
            ),
            onRefreshAll = {},
            onOpenSettings = {},
            onHealthPillClick = {},
            onAddWatch = {},
            onOpenWatchDetail = {},
            onCheckNow = {},
            onTogglePause = {},
            onRefreshMovieGroup = {},
            onStopAllForMovie = {}
        )
    }
}

@Preview(showBackground = true)
@Composable
private fun HomeScreenEmptyPreview() {
    MySeatTheme {
        HomeScreen(
            state = HomeUiState(
                watches = emptyList(),
                providers = PreviewFixtures.sampleProvidersCooldown,
                backendConnected = true,
                backendLabel = "Oracle HYD",
                nowMs = PreviewFixtures.previewNowMs
            ),
            onRefreshAll = {},
            onOpenSettings = {},
            onHealthPillClick = {},
            onAddWatch = {},
            onOpenWatchDetail = {},
            onCheckNow = {},
            onTogglePause = {},
            onRefreshMovieGroup = {},
            onStopAllForMovie = {}
        )
    }
}
