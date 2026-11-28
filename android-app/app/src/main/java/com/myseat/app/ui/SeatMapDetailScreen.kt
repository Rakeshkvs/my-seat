package com.myseat.app.ui

import android.graphics.Paint
import android.graphics.Typeface
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.horizontalScroll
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.filled.Bolt
import androidx.compose.material.icons.filled.CenterFocusStrong
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.ErrorOutline
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.drawscope.withTransform
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import com.myseat.app.model.NormalizedSeatMap
import com.myseat.app.model.SeatRules
import com.myseat.app.model.SeatState
import com.myseat.app.model.WatchDTO
import com.myseat.app.ui.preview.PreviewFixtures
import com.myseat.app.ui.theme.MySeatTheme
import com.myseat.app.ui.theme.SeatBestsellerColor
import com.myseat.app.ui.theme.SeatFreeColor
import com.myseat.app.ui.theme.SeatMatchedColor
import com.myseat.app.ui.theme.SeatSkippedColor
import com.myseat.app.ui.theme.SeatSkippedLightColor
import com.myseat.app.ui.theme.SeatSoldColor
import com.myseat.app.ui.theme.SeatSoldLightColor
import com.myseat.app.ui.theme.StatusOpenColor
import com.myseat.app.ui.theme.StatusRetryingColor
import com.myseat.app.ui.theme.StatusWatchingColor
import java.util.Locale
import kotlin.math.roundToInt

data class SeatMapDetailUiState(
    val watch: WatchDTO,
    val seatMap: NormalizedSeatMap? = null,
    val isLoading: Boolean = false,
    val isCheckingNow: Boolean = false,
    val errorMessage: String = ""
)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SeatMapDetailScreen(
    state: SeatMapDetailUiState,
    onNavigateBack: () -> Unit,
    onCheckNow: () -> Unit,
    onUpdateRules: (SeatRules, Boolean) -> Unit,
    onOpenProviderApp: () -> Unit,
    onOpenInChrome: () -> Unit,
    onTogglePause: () -> Unit,
    onDeleteWatch: () -> Unit,
    modifier: Modifier = Modifier
) {
    val watch = state.watch
    val isBms = watch.provider.equals("bms", ignoreCase = true)
    var showEditRulesDialog by remember { mutableStateOf(false) }
    var showDeleteConfirm by remember { mutableStateOf(false) }

    Scaffold(
        modifier = modifier,
        topBar = {
            TopAppBar(
                title = {
                    Column {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Text(
                                text = watch.movieTitle,
                                style = MaterialTheme.typography.titleMedium,
                                fontWeight = FontWeight.Bold,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f, fill = false)
                            )
                            ProviderChip(provider = watch.provider)
                        }
                        Text(
                            text = buildString {
                                append(watch.venueName)
                                if (watch.showTimeIst.isNotBlank()) {
                                    append(" · ")
                                    append(watch.showTimeIst)
                                }
                            },
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                },
                navigationIcon = {
                    IconButton(onClick = onNavigateBack) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.ArrowBack,
                            contentDescription = "Back"
                        )
                    }
                },
                actions = {
                    WatchStatusBadge(
                        displayState = watch.displayState,
                        modifier = Modifier.padding(end = 12.dp)
                    )
                },
                colors = TopAppBarDefaults.topAppBarColors(
                    containerColor = MaterialTheme.colorScheme.surface
                )
            )
        }
    ) { innerPadding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding)
                .padding(horizontal = 16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            TextSummaryBanner(watch = watch)

            val hasUnknown = state.seatMap?.hasUnknownStatuses == true || watch.hasUnknownStatuses
            val errorBannerText = state.errorMessage.ifBlank { watch.lastError }
            if (hasUnknown || errorBannerText.isNotBlank()) {
                DetailWarningBanner(
                    hasUnknownStatuses = hasUnknown,
                    unknownCodes = state.seatMap?.unknownStatusCodes.orEmpty(),
                    errorMessage = errorBannerText
                )
            }

            QuickActionsRow(
                watch = watch,
                isBms = isBms,
                isCheckingNow = state.isCheckingNow,
                onCheckNow = onCheckNow,
                onEditRules = { showEditRulesDialog = true },
                onOpenProviderApp = onOpenProviderApp,
                onOpenInChrome = onOpenInChrome,
                onTogglePause = onTogglePause,
                onDeleteClick = { showDeleteConfirm = true }
            )

            val seatMap = state.seatMap
            if (state.isLoading && seatMap == null) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f),
                    contentAlignment = Alignment.Center
                ) {
                    CircularProgressIndicator()
                }
            } else if (seatMap == null || seatMap.rows.isEmpty() || seatMap.maxColumns <= 0) {
                SeatMapFallbackCard(
                    watch = watch,
                    isCheckingNow = state.isCheckingNow,
                    onCheckNow = onCheckNow,
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f)
                )
            } else {
                InteractiveSeatMapSection(
                    watch = watch,
                    seatMap = seatMap,
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f)
                        .padding(bottom = 12.dp)
                )
            }
        }
    }

    if (showEditRulesDialog) {
        EditRulesDialog(
            initialRules = watch.rules,
            initialPriority = watch.priority,
            showPriority = isBms,
            onDismiss = { showEditRulesDialog = false },
            onConfirm = { newRules, newPriority ->
                onUpdateRules(newRules, newPriority)
                showEditRulesDialog = false
            }
        )
    }

    if (showDeleteConfirm) {
        AlertDialog(
            onDismissRequest = { showDeleteConfirm = false },
            title = { Text("Delete watch?") },
            text = {
                Text("Remove ${watch.venueName} (${watch.showTimeIst}) permanently?")
            },
            confirmButton = {
                Button(
                    onClick = {
                        showDeleteConfirm = false
                        onDeleteWatch()
                    },
                    colors = ButtonDefaults.buttonColors(
                        containerColor = MaterialTheme.colorScheme.error,
                        contentColor = MaterialTheme.colorScheme.onError
                    )
                ) {
                    Text("Delete")
                }
            },
            dismissButton = {
                TextButton(onClick = { showDeleteConfirm = false }) {
                    Text("Cancel")
                }
            }
        )
    }
}

@Composable
private fun TextSummaryBanner(watch: WatchDTO) {
    val hasNotified = watch.notifiedSeatKeys.isNotEmpty()
    val hasBaselineOpen = !hasNotified && watch.freeSeatCount > 0
    val bannerColor = when {
        hasNotified -> StatusOpenColor.copy(alpha = 0.14f)
        hasBaselineOpen -> SeatFreeColor.copy(alpha = 0.12f)
        else -> MaterialTheme.colorScheme.surfaceContainerHigh
    }
    val borderColor = when {
        hasNotified -> StatusOpenColor.copy(alpha = 0.45f)
        hasBaselineOpen -> SeatFreeColor.copy(alpha = 0.40f)
        else -> MaterialTheme.colorScheme.outlineVariant
    }
    val titleColor = when {
        hasNotified -> StatusOpenColor
        hasBaselineOpen -> StatusWatchingColor
        else -> MaterialTheme.colorScheme.onSurface
    }

    Surface(
        shape = RoundedCornerShape(14.dp),
        color = bannerColor,
        border = BorderStroke(1.dp, borderColor),
        modifier = Modifier.fillMaxWidth()
    ) {
        Column(
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
            verticalArrangement = Arrangement.spacedBy(2.dp)
        ) {
            val summaryText = when {
                watch.matchSummary.isNotBlank() -> watch.matchSummary
                hasNotified -> "${watch.notifiedSeatKeys.size} newly unblocked · ${watch.freeSeatCount} free total"
                watch.matchedBlocks.isNotEmpty() -> "${watch.freeSeatCount} free · Match: " +
                    watch.matchedBlocks.joinToString(", ") {
                        formatMatchedBlockSummary(it)
                    }
                hasBaselineOpen -> "${watch.freeSeatCount} already open · watching for new drops"
                else -> "${watch.freeSeatCount} free · No matching contiguous block yet"
            }
            Text(
                text = summaryText,
                style = MaterialTheme.typography.titleSmall,
                fontWeight = FontWeight.Bold,
                color = titleColor
            )
            Text(
                text = "Rules: ${formatRulesPill(watch.rules)}" +
                    if (watch.priority && watch.provider.equals("bms", true)) " · Priority fast-lane" else "",
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
        }
    }
}

@Composable
private fun DetailWarningBanner(
    hasUnknownStatuses: Boolean,
    unknownCodes: List<String>,
    errorMessage: String
) {
    val text = buildString {
        if (hasUnknownStatuses) {
            append("Unknown seat statuses detected")
            if (unknownCodes.isNotEmpty()) append(" (${unknownCodes.joinToString()})")
            append(" — treated as unavailable.")
        }
        if (errorMessage.isNotBlank()) {
            if (isNotEmpty()) append("\n")
            append(errorMessage)
        }
    }
    Surface(
        shape = RoundedCornerShape(12.dp),
        color = StatusRetryingColor.copy(alpha = 0.15f),
        border = BorderStroke(1.dp, StatusRetryingColor.copy(alpha = 0.45f)),
        modifier = Modifier.fillMaxWidth()
    ) {
        Row(
            modifier = Modifier.padding(10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Icon(
                imageVector = if (hasUnknownStatuses) Icons.Filled.Warning else Icons.Filled.ErrorOutline,
                contentDescription = null,
                tint = StatusRetryingColor,
                modifier = Modifier.size(18.dp)
            )
            Text(
                text = text,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurface
            )
        }
    }
}

@Composable
private fun QuickActionsRow(
    watch: WatchDTO,
    isBms: Boolean,
    isCheckingNow: Boolean,
    onCheckNow: () -> Unit,
    onEditRules: () -> Unit,
    onOpenProviderApp: () -> Unit,
    onOpenInChrome: () -> Unit,
    onTogglePause: () -> Unit,
    onDeleteClick: () -> Unit
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .horizontalScroll(rememberScrollState()),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        FilledTonalButton(
            onClick = onCheckNow,
            enabled = !isCheckingNow,
            contentPadding = PaddingValues(horizontal = 12.dp, vertical = 8.dp)
        ) {
            if (isCheckingNow) {
                CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
            } else {
                Icon(Icons.Filled.Refresh, contentDescription = null, modifier = Modifier.size(16.dp))
            }
            Spacer(modifier = Modifier.width(6.dp))
            Text("Check Now")
        }

        OutlinedButton(
            onClick = onEditRules,
            contentPadding = PaddingValues(horizontal = 12.dp, vertical = 8.dp)
        ) {
            Icon(Icons.Filled.Edit, contentDescription = null, modifier = Modifier.size(16.dp))
            Spacer(modifier = Modifier.width(6.dp))
            Text("Edit Rules")
        }

        if (isBms) {
            Button(
                onClick = onOpenProviderApp,
                contentPadding = PaddingValues(horizontal = 12.dp, vertical = 8.dp)
            ) {
                Icon(
                    Icons.AutoMirrored.Filled.OpenInNew,
                    contentDescription = null,
                    modifier = Modifier.size(16.dp)
                )
                Spacer(modifier = Modifier.width(6.dp))
                Text("Open BMS")
            }
        } else {
            Button(
                onClick = onOpenInChrome,
                contentPadding = PaddingValues(horizontal = 12.dp, vertical = 8.dp)
            ) {
                Icon(
                    Icons.AutoMirrored.Filled.OpenInNew,
                    contentDescription = null,
                    modifier = Modifier.size(16.dp)
                )
                Spacer(modifier = Modifier.width(6.dp))
                Text("Open in Chrome")
            }
            OutlinedButton(
                onClick = onOpenProviderApp,
                contentPadding = PaddingValues(horizontal = 12.dp, vertical = 8.dp)
            ) {
                Text("District App")
            }
        }

        if (watch.status != "ENDED") {
            OutlinedButton(
                onClick = onTogglePause,
                contentPadding = PaddingValues(horizontal = 12.dp, vertical = 8.dp)
            ) {
                Icon(
                    imageVector = if (watch.status == "PAUSED") Icons.Filled.PlayArrow else Icons.Filled.Pause,
                    contentDescription = null,
                    modifier = Modifier.size(16.dp)
                )
                Spacer(modifier = Modifier.width(6.dp))
                Text(if (watch.status == "PAUSED") "Resume" else "Pause")
            }
        }

        IconButton(onClick = onDeleteClick) {
            Icon(
                imageVector = Icons.Filled.Delete,
                contentDescription = "Delete watch",
                tint = MaterialTheme.colorScheme.error
            )
        }
    }
}

@Composable
private fun InteractiveSeatMapSection(
    watch: WatchDTO,
    seatMap: NormalizedSeatMap,
    modifier: Modifier = Modifier
) {
    var scale by remember { mutableFloatStateOf(1f) }
    var offset by remember { mutableStateOf(Offset.Zero) }
    LaunchedEffect(seatMap.fetchedAtMs) {
        scale = 1f
        offset = Offset.Zero
    }

    val notifiedKeySet = remember(watch.notifiedSeatKeys) {
        watch.notifiedSeatKeys.toSet()
    }

    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val soldColor = if (isDark) SeatSoldColor else SeatSoldLightColor
    val skippedColor = if (isDark) SeatSkippedColor else SeatSkippedLightColor
    val labelTextColor = MaterialTheme.colorScheme.onSurfaceVariant
    val areaHeaderColor = MaterialTheme.colorScheme.onSurface
    val screenBarColor = MaterialTheme.colorScheme.primary

    val areaPaint = remember(areaHeaderColor) {
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = areaHeaderColor.toArgb()
            typeface = Typeface.create(Typeface.DEFAULT, Typeface.BOLD)
            textAlign = Paint.Align.CENTER
        }
    }
    val rowLabelPaint = remember(labelTextColor) {
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = labelTextColor.toArgb()
            typeface = Typeface.create(Typeface.DEFAULT, Typeface.BOLD)
            textAlign = Paint.Align.CENTER
        }
    }
    val seatNumPaint = remember {
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = Color.White.toArgb()
            typeface = Typeface.create(Typeface.DEFAULT, Typeface.BOLD)
            textAlign = Paint.Align.CENTER
        }
    }
    val screenLabelPaint = remember(screenBarColor) {
        Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = screenBarColor.toArgb()
            typeface = Typeface.create(Typeface.DEFAULT, Typeface.BOLD)
            textAlign = Paint.Align.CENTER
        }
    }

    Card(
        shape = RoundedCornerShape(16.dp),
        colors = CardDefaults.cardColors(
            containerColor = MaterialTheme.colorScheme.surfaceContainerLowest
        ),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = modifier
    ) {
        Column(modifier = Modifier.fillMaxSize()) {
            // Legend + Reset Zoom header
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(MaterialTheme.colorScheme.surfaceContainer)
                    .padding(horizontal = 12.dp, vertical = 8.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                SeatLegendRow(
                    soldColor = soldColor,
                    skippedColor = skippedColor,
                    modifier = Modifier.weight(1f)
                )
                if (scale != 1f || offset != Offset.Zero) {
                    AssistChip(
                        onClick = {
                            scale = 1f
                            offset = Offset.Zero
                        },
                        leadingIcon = {
                            Icon(
                                imageVector = Icons.Filled.CenterFocusStrong,
                                contentDescription = null,
                                modifier = Modifier.size(14.dp)
                            )
                        },
                        label = {
                            Text(
                                text = "${String.format(Locale.US, "%.1fx", scale)} Reset",
                                style = MaterialTheme.typography.labelSmall
                            )
                        },
                        modifier = Modifier.height(28.dp)
                    )
                }
            }

            // Zoomable & Pannable 2D Canvas
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f)
                    .clipToBounds()
                    .pointerInput(Unit) {
                        detectTransformGestures { centroid, pan, zoom, _ ->
                            val newScale = (scale * zoom).coerceIn(0.6f, 3.5f)
                            val zoomFactor = newScale / scale
                            offset = (offset - centroid) * zoomFactor + centroid + pan
                            scale = newScale
                        }
                    }
            ) {
                Canvas(modifier = Modifier.fillMaxSize()) {
                    val rows = seatMap.rows
                    val minCol = rows.flatMap { it.cells }.minOfOrNull { it.columnIndex } ?: 0
                    val maxCol = rows.flatMap { it.cells }.maxOfOrNull { it.columnIndex }
                        ?: (seatMap.maxColumns - 1).coerceAtLeast(0)
                    val colSpan = (maxCol - minCol + 1).coerceAtLeast(seatMap.maxColumns).coerceAtLeast(1)

                    val horizontalMargin = 20.dp.toPx()
                    val rowLabelWidth = 26.dp.toPx()
                    val usableWidth = (size.width - horizontalMargin * 2f - rowLabelWidth).coerceAtLeast(120f)
                    val cellStep = usableWidth / colSpan.toFloat()
                    val seatSize = (cellStep * 0.80f).coerceAtLeast(6f)
                    val rowStep = (seatSize * 1.28f).coerceAtLeast(10f)
                    val areaHeaderHeight = (seatSize * 1.45f).coerceAtLeast(18f)
                    val aisleExtraGap = seatSize * 0.72f
                    val gridStartX = horizontalMargin + rowLabelWidth

                    withTransform({
                        translate(left = offset.x, top = offset.y)
                        scale(scaleX = scale, scaleY = scale, pivot = Offset.Zero)
                    }) {
                        var cursorY = 16.dp.toPx()
                        var lastArea = ""

                        areaPaint.textSize = (seatSize * 0.62f).coerceIn(9f, 22f)
                        rowLabelPaint.textSize = (seatSize * 0.56f).coerceIn(8f, 20f)
                        seatNumPaint.textSize = (seatSize * 0.44f).coerceIn(7f, 16f)
                        screenLabelPaint.textSize = (seatSize * 0.56f).coerceIn(9f, 18f)

                        rows.forEach { row ->
                            if (row.areaLabel.isNotBlank() && row.areaLabel != lastArea) {
                                lastArea = row.areaLabel
                                val headerText = if (row.price > 0.0) {
                                    "${row.areaLabel} · ₹${row.price.roundToInt()}"
                                } else {
                                    row.areaLabel
                                }
                                drawIntoCanvas { canvas ->
                                    canvas.nativeCanvas.drawText(
                                        headerText,
                                        gridStartX + (colSpan * cellStep) / 2f,
                                        cursorY + areaHeaderHeight * 0.65f,
                                        areaPaint
                                    )
                                }
                                cursorY += areaHeaderHeight
                            }

                            val isSkipped = row.screenRowIndex < watch.rules.skipFrontRows

                            // Row label on left
                            drawIntoCanvas { canvas ->
                                canvas.nativeCanvas.drawText(
                                    row.rowLabel,
                                    horizontalMargin + rowLabelWidth * 0.45f,
                                    cursorY + seatSize * 0.70f,
                                    rowLabelPaint
                                )
                            }

                            row.cells.forEach { cell ->
                                if (cell.state == SeatState.GANGWAY) return@forEach

                                val colOffset = (cell.columnIndex - minCol).coerceAtLeast(0)
                                val left = gridStartX + colOffset * cellStep + (cellStep - seatSize) / 2f
                                val top = cursorY
                                val seatKey = "${row.areaLabel}|${row.rowLabel}|${cell.displayNumber}"
                                val isNotified = !isSkipped &&
                                    cell.state == SeatState.FREE &&
                                    seatKey in notifiedKeySet

                                val fillColor = when {
                                    isSkipped -> skippedColor.copy(alpha = 0.55f)
                                    cell.state == SeatState.FREE ->
                                        if (isNotified) SeatMatchedColor else SeatFreeColor
                                    else -> soldColor.copy(alpha = 0.50f)
                                }

                                val corner = CornerRadius(seatSize * 0.22f, seatSize * 0.22f)
                                drawRoundRect(
                                    color = fillColor,
                                    topLeft = Offset(left, top),
                                    size = Size(seatSize, seatSize),
                                    cornerRadius = corner
                                )

                                if (isSkipped) {
                                    // Subtle hatch mark indicating skipped front row
                                    drawLine(
                                        color = labelTextColor.copy(alpha = 0.35f),
                                        start = Offset(left + seatSize * 0.2f, top + seatSize * 0.8f),
                                        end = Offset(left + seatSize * 0.8f, top + seatSize * 0.2f),
                                        strokeWidth = 1.2f
                                    )
                                } else if (cell.isBestseller && cell.state == SeatState.FREE) {
                                    // Bestseller amber ring + corner dot
                                    drawRoundRect(
                                        color = SeatBestsellerColor,
                                        topLeft = Offset(left, top),
                                        size = Size(seatSize, seatSize),
                                        cornerRadius = corner,
                                        style = Stroke(width = (seatSize * 0.12f).coerceAtLeast(1.8f))
                                    )
                                    drawCircle(
                                        color = SeatBestsellerColor,
                                        radius = (seatSize * 0.14f).coerceAtLeast(2.2f),
                                        center = Offset(left + seatSize * 0.82f, top + seatSize * 0.18f)
                                    )
                                } else if (isNotified) {
                                    drawRoundRect(
                                        color = Color.White.copy(alpha = 0.7f),
                                        topLeft = Offset(left, top),
                                        size = Size(seatSize, seatSize),
                                        cornerRadius = corner,
                                        style = Stroke(width = 1.5f)
                                    )
                                }

                                if (!isSkipped && cell.displayNumber.isNotBlank() && seatSize * scale >= 14f) {
                                    seatNumPaint.color = when {
                                        cell.state == SeatState.FREE -> Color.White.toArgb()
                                        else -> Color.White.copy(alpha = 0.55f).toArgb()
                                    }
                                    drawIntoCanvas { canvas ->
                                        canvas.nativeCanvas.drawText(
                                            cell.displayNumber,
                                            left + seatSize / 2f,
                                            top + seatSize * 0.67f,
                                            seatNumPaint
                                        )
                                    }
                                }
                            }

                            cursorY += rowStep
                            if (row.aisleGapAfter) {
                                cursorY += aisleExtraGap
                            }
                        }

                        // Curved "SCREEN THIS WAY" indicator bar at bottom
                        cursorY += seatSize * 1.1f
                        val screenLeft = gridStartX + usableWidth * 0.10f
                        val screenRight = gridStartX + usableWidth * 0.90f
                        val screenMidX = (screenLeft + screenRight) / 2f
                        val curvePath = Path().apply {
                            moveTo(screenLeft, cursorY + 8f)
                            quadraticTo(screenMidX, cursorY - 12f, screenRight, cursorY + 8f)
                        }
                        drawPath(
                            path = curvePath,
                            color = screenBarColor,
                            style = Stroke(width = 4.dp.toPx(), cap = StrokeCap.Round)
                        )
                        drawIntoCanvas { canvas ->
                            canvas.nativeCanvas.drawText(
                                "SCREEN THIS WAY",
                                screenMidX,
                                cursorY + 26.dp.toPx(),
                                screenLabelPaint
                            )
                        }
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun SeatLegendRow(
    soldColor: Color,
    skippedColor: Color,
    modifier: Modifier = Modifier
) {
    FlowRow(
        modifier = modifier,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp)
    ) {
        LegendDot(color = SeatMatchedColor, label = "Notified")
        LegendDot(color = SeatFreeColor, label = "Open")
        LegendDot(color = SeatBestsellerColor, label = "★ Bestseller", ringOnly = true)
        LegendDot(color = soldColor, label = "Sold")
        LegendDot(color = skippedColor, label = "Skipped")
    }
}

@Composable
private fun LegendDot(
    color: Color,
    label: String,
    ringOnly: Boolean = false
) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp)
    ) {
        Box(
            modifier = Modifier
                .size(10.dp)
                .clip(RoundedCornerShape(3.dp))
                .background(if (ringOnly) SeatFreeColor else color)
        ) {
            if (ringOnly) {
                Surface(
                    modifier = Modifier.fillMaxSize(),
                    shape = RoundedCornerShape(3.dp),
                    color = Color.Transparent,
                    border = BorderStroke(2.dp, color)
                ) {}
            }
        }
        Text(
            text = label,
            style = MaterialTheme.typography.labelSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant
        )
    }
}

@Composable
private fun SeatMapFallbackCard(
    watch: WatchDTO,
    isCheckingNow: Boolean,
    onCheckNow: () -> Unit,
    modifier: Modifier = Modifier
) {
    Card(
        shape = RoundedCornerShape(16.dp),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = modifier
    ) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(24.dp),
            verticalArrangement = Arrangement.Center,
            horizontalAlignment = Alignment.CenterHorizontally
        ) {
            Text(
                text = "2D Seat Map Unavailable",
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.Bold
            )
            Spacer(modifier = Modifier.height(6.dp))
            Text(
                text = if (watch.freeSeatCount > 0) {
                    "${watch.freeSeatCount} free seats reported. Tap Check Now to fetch live layout geometry."
                } else {
                    "No cached seat layout yet. Tap Check Now to fetch the latest layout."
                },
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
            Spacer(modifier = Modifier.height(16.dp))
            FilledTonalButton(
                onClick = onCheckNow,
                enabled = !isCheckingNow
            ) {
                Icon(Icons.Filled.Refresh, contentDescription = null, modifier = Modifier.size(18.dp))
                Spacer(modifier = Modifier.width(8.dp))
                Text("Check Now")
            }
        }
    }
}

@Composable
private fun EditRulesDialog(
    initialRules: SeatRules,
    initialPriority: Boolean,
    showPriority: Boolean,
    onDismiss: () -> Unit,
    onConfirm: (SeatRules, Boolean) -> Unit
) {
    var rules by remember(initialRules) { mutableStateOf(initialRules) }
    var priority by remember(initialPriority) { mutableStateOf(initialPriority) }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("Edit Watch Rules") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                StepperRow(
                    label = "Min adjacent seats",
                    value = rules.minAdjacent,
                    range = 1..6,
                    onValueChange = { rules = rules.copy(minAdjacent = it) }
                )
                StepperRow(
                    label = "Skip front rows",
                    value = rules.skipFrontRows,
                    range = 0..10,
                    onValueChange = { rules = rules.copy(skipFrontRows = it) }
                )
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        text = "Bestseller seats only ★",
                        style = MaterialTheme.typography.bodyMedium,
                        modifier = Modifier.weight(1f)
                    )
                    Switch(
                        checked = rules.bestsellerOnly,
                        onCheckedChange = { rules = rules.copy(bestsellerOnly = it) }
                    )
                }
                if (showPriority) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Row(
                            modifier = Modifier.weight(1f),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Filled.Bolt,
                                contentDescription = null,
                                tint = SeatBestsellerColor,
                                modifier = Modifier.size(18.dp)
                            )
                            Text(
                                text = "BMS Priority fast-lane",
                                style = MaterialTheme.typography.bodyMedium
                            )
                        }
                        Switch(
                            checked = priority,
                            onCheckedChange = { priority = it }
                        )
                    }
                }
            }
        },
        confirmButton = {
            Button(onClick = { onConfirm(rules, priority) }) {
                Text("Save")
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) {
                Text("Cancel")
            }
        }
    )
}

@Preview(showBackground = true)
@Composable
private fun SeatMapDetailScreenPreview() {
    MySeatTheme {
        SeatMapDetailScreen(
            state = SeatMapDetailUiState(
                watch = PreviewFixtures.sampleWatches[0],
                seatMap = PreviewFixtures.sampleSeatMap
            ),
            onNavigateBack = {},
            onCheckNow = {},
            onUpdateRules = { _, _ -> },
            onOpenProviderApp = {},
            onOpenInChrome = {},
            onTogglePause = {},
            onDeleteWatch = {}
        )
    }
}

@Preview(showBackground = true)
@Composable
private fun SeatMapDetailFallbackPreview() {
    MySeatTheme {
        SeatMapDetailScreen(
            state = SeatMapDetailUiState(
                watch = PreviewFixtures.sampleWatches[1],
                seatMap = null
            ),
            onNavigateBack = {},
            onCheckNow = {},
            onUpdateRules = { _, _ -> },
            onOpenProviderApp = {},
            onOpenInChrome = {},
            onTogglePause = {},
            onDeleteWatch = {}
        )
    }
}
