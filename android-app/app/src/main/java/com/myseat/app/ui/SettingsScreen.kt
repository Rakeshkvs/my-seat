package com.myseat.app.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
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
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.ErrorOutline
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Visibility
import androidx.compose.material.icons.filled.VisibilityOff
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import com.myseat.app.model.CityDTO
import com.myseat.app.model.ProviderHealthDTO
import com.myseat.app.model.SeatRules
import com.myseat.app.ui.preview.PreviewFixtures
import com.myseat.app.ui.theme.MySeatTheme
import com.myseat.app.ui.theme.StatusFailedColor
import com.myseat.app.ui.theme.StatusOpenColor
import com.myseat.app.ui.theme.StatusRetryingColor
import kotlinx.coroutines.delay
import java.util.Locale

data class SettingsUiState(
    val backendUrl: String = "",
    val bearerToken: String = "",
    val isTestingConnection: Boolean = false,
    val connectionTestSuccess: Boolean? = null,
    val connectionTestMessage: String = "",
    val homeCity: CityDTO = PreviewFixtures.presetCities.first(),
    val presetCities: List<CityDTO> = PreviewFixtures.presetCities,
    val defaultRules: SeatRules = SeatRules(),
    val backendConnected: Boolean = false,
    val uptimeSec: Long = 0L,
    val providers: Map<String, ProviderHealthDTO> = emptyMap(),
    val bmsCookieOverride: String = "",
    val districtCookieOverride: String = "",
    val isSavingCookie: Boolean = false,
    val nowMs: Long = System.currentTimeMillis()
)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SettingsScreen(
    state: SettingsUiState,
    onNavigateBack: () -> Unit,
    onBackendUrlChange: (String) -> Unit,
    onBearerTokenChange: (String) -> Unit,
    onTestConnection: () -> Unit,
    onHomeCityChange: (CityDTO) -> Unit,
    onDefaultRulesChange: (SeatRules) -> Unit,
    onRefreshDiagnostics: () -> Unit,
    onBmsCookieChange: (String) -> Unit,
    onDistrictCookieChange: (String) -> Unit,
    onSaveCookieOverride: (provider: String, cookie: String) -> Unit,
    modifier: Modifier = Modifier
) {
    var liveNowMs by remember(state.nowMs) { mutableLongStateOf(state.nowMs) }
    val hasActiveCooldown = state.providers.values.any { it.cooldownUntilMs > liveNowMs }
    LaunchedEffect(hasActiveCooldown, state.nowMs) {
        if (hasActiveCooldown) {
            while (true) {
                delay(1_000L)
                liveNowMs += 1_000L
            }
        }
    }

    Scaffold(
        modifier = modifier,
        topBar = {
            TopAppBar(
                title = {
                    Text("Settings & Diagnostics", fontWeight = FontWeight.Bold)
                },
                navigationIcon = {
                    IconButton(onClick = onNavigateBack) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.ArrowBack,
                            contentDescription = "Back"
                        )
                    }
                },
                colors = TopAppBarDefaults.topAppBarColors(
                    containerColor = MaterialTheme.colorScheme.surface
                )
            )
        }
    ) { innerPadding ->
        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding),
            contentPadding = PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp)
        ) {
            item(key = "connection") {
                ConnectionSectionCard(
                    backendUrl = state.backendUrl,
                    bearerToken = state.bearerToken,
                    isTesting = state.isTestingConnection,
                    testSuccess = state.connectionTestSuccess,
                    testMessage = state.connectionTestMessage,
                    onBackendUrlChange = onBackendUrlChange,
                    onBearerTokenChange = onBearerTokenChange,
                    onTestConnection = onTestConnection
                )
            }

            item(key = "home_city") {
                HomeCitySectionCard(
                    homeCity = state.homeCity,
                    presets = state.presetCities,
                    onHomeCityChange = onHomeCityChange
                )
            }

            item(key = "default_rules") {
                DefaultRulesSectionCard(
                    rules = state.defaultRules,
                    onRulesChange = onDefaultRulesChange
                )
            }

            item(key = "diagnostics") {
                DiagnosticsSection(
                    backendConnected = state.backendConnected,
                    uptimeSec = state.uptimeSec,
                    providers = state.providers,
                    bmsCookieOverride = state.bmsCookieOverride,
                    districtCookieOverride = state.districtCookieOverride,
                    isSavingCookie = state.isSavingCookie,
                    nowMs = liveNowMs,
                    onRefreshDiagnostics = onRefreshDiagnostics,
                    onBmsCookieChange = onBmsCookieChange,
                    onDistrictCookieChange = onDistrictCookieChange,
                    onSaveCookieOverride = onSaveCookieOverride
                )
            }
        }
    }
}

@Composable
private fun SettingsCard(
    title: String,
    subtitle: String = "",
    trailing: (@Composable () -> Unit)? = null,
    content: @Composable () -> Unit
) {
    Card(
        shape = RoundedCornerShape(16.dp),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = Modifier.fillMaxWidth()
    ) {
        Column(
            modifier = Modifier.padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = title,
                        style = MaterialTheme.typography.titleMedium,
                        fontWeight = FontWeight.Bold
                    )
                    if (subtitle.isNotBlank()) {
                        Text(
                            text = subtitle,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                }
                trailing?.invoke()
            }
            content()
        }
    }
}

@Composable
private fun ConnectionSectionCard(
    backendUrl: String,
    bearerToken: String,
    isTesting: Boolean,
    testSuccess: Boolean?,
    testMessage: String,
    onBackendUrlChange: (String) -> Unit,
    onBearerTokenChange: (String) -> Unit,
    onTestConnection: () -> Unit
) {
    var showToken by remember { mutableStateOf(false) }

    SettingsCard(
        title = "Backend Connection",
        subtitle = "Oracle Hyderabad Go server + Caddy TLS"
    ) {
        OutlinedTextField(
            value = backendUrl,
            onValueChange = onBackendUrlChange,
            label = { Text("Backend Base URL") },
            placeholder = { Text("https://myseat.duckdns.org") },
            singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri),
            modifier = Modifier.fillMaxWidth()
        )

        OutlinedTextField(
            value = bearerToken,
            onValueChange = onBearerTokenChange,
            label = { Text("Bearer Token") },
            singleLine = true,
            visualTransformation = if (showToken) VisualTransformation.None else PasswordVisualTransformation(),
            trailingIcon = {
                IconButton(onClick = { showToken = !showToken }) {
                    Icon(
                        imageVector = if (showToken) Icons.Filled.VisibilityOff else Icons.Filled.Visibility,
                        contentDescription = if (showToken) "Hide token" else "Show token"
                    )
                }
            },
            modifier = Modifier.fillMaxWidth()
        )

        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            FilledTonalButton(
                onClick = onTestConnection,
                enabled = !isTesting && backendUrl.isNotBlank()
            ) {
                if (isTesting) {
                    CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                    Spacer(modifier = Modifier.width(8.dp))
                }
                Text("Test Connection")
            }

            if (testMessage.isNotBlank()) {
                val color = when (testSuccess) {
                    true -> StatusOpenColor
                    false -> StatusFailedColor
                    null -> MaterialTheme.colorScheme.onSurfaceVariant
                }
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                    modifier = Modifier.weight(1f)
                ) {
                    if (testSuccess != null) {
                        Icon(
                            imageVector = if (testSuccess) Icons.Filled.CheckCircle else Icons.Filled.ErrorOutline,
                            contentDescription = null,
                            tint = color,
                            modifier = Modifier.size(16.dp)
                        )
                    }
                    Text(
                        text = testMessage,
                        style = MaterialTheme.typography.bodySmall,
                        color = color
                    )
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun HomeCitySectionCard(
    homeCity: CityDTO,
    presets: List<CityDTO>,
    onHomeCityChange: (CityDTO) -> Unit
) {
    SettingsCard(
        title = "Home City",
        subtitle = "Default city when opening Add Watch"
    ) {
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            presets.forEach { preset ->
                val selected = preset.slug.equals(homeCity.slug, ignoreCase = true)
                FilterChip(
                    selected = selected,
                    onClick = { onHomeCityChange(preset) },
                    label = { Text(preset.name) }
                )
            }
        }

        Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            OutlinedTextField(
                value = homeCity.name,
                onValueChange = { onHomeCityChange(homeCity.copy(name = it)) },
                label = { Text("City Name") },
                singleLine = true,
                modifier = Modifier.weight(1f)
            )
            OutlinedTextField(
                value = homeCity.slug,
                onValueChange = { onHomeCityChange(homeCity.copy(slug = it)) },
                label = { Text("City Slug") },
                singleLine = true,
                modifier = Modifier.weight(1f)
            )
        }

        Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            OutlinedTextField(
                value = if (homeCity.id == 0) "" else homeCity.id.toString(),
                onValueChange = { raw ->
                    val parsed = raw.filter { it.isDigit() }.toIntOrNull() ?: 0
                    onHomeCityChange(homeCity.copy(id = parsed))
                },
                label = { Text("District City ID") },
                singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                modifier = Modifier.weight(1f)
            )
            OutlinedTextField(
                value = homeCity.regionCode,
                onValueChange = { onHomeCityChange(homeCity.copy(regionCode = it.uppercase(Locale.US))) },
                label = { Text("BMS Region Code") },
                singleLine = true,
                modifier = Modifier.weight(1f)
            )
        }
    }
}

@Composable
private fun DefaultRulesSectionCard(
    rules: SeatRules,
    onRulesChange: (SeatRules) -> Unit
) {
    SettingsCard(
        title = "Default Seat Rules",
        subtitle = "Applied automatically to new watches"
    ) {
        StepperRow(
            label = "Default min adjacent seats",
            value = rules.minAdjacent,
            range = 1..6,
            onValueChange = { onRulesChange(rules.copy(minAdjacent = it)) }
        )
        StepperRow(
            label = "Default skip front rows",
            value = rules.skipFrontRows,
            range = 0..10,
            onValueChange = { onRulesChange(rules.copy(skipFrontRows = it)) }
        )
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(
                text = "Default bestseller seats only ★",
                style = MaterialTheme.typography.bodyMedium,
                modifier = Modifier.weight(1f)
            )
            Switch(
                checked = rules.bestsellerOnly,
                onCheckedChange = { onRulesChange(rules.copy(bestsellerOnly = it)) }
            )
        }
    }
}

@Composable
private fun DiagnosticsSection(
    backendConnected: Boolean,
    uptimeSec: Long,
    providers: Map<String, ProviderHealthDTO>,
    bmsCookieOverride: String,
    districtCookieOverride: String,
    isSavingCookie: Boolean,
    nowMs: Long,
    onRefreshDiagnostics: () -> Unit,
    onBmsCookieChange: (String) -> Unit,
    onDistrictCookieChange: (String) -> Unit,
    onSaveCookieOverride: (String, String) -> Unit
) {
    SettingsCard(
        title = "Diagnostics",
        subtitle = if (backendConnected) {
            "Connected · Uptime ${formatUptime(uptimeSec)}"
        } else {
            "Backend unreachable"
        },
        trailing = {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Surface(
                    shape = CircleShape,
                    color = (if (backendConnected) StatusOpenColor else StatusFailedColor).copy(alpha = 0.16f)
                ) {
                    Text(
                        text = if (backendConnected) "Online" else "Offline",
                        style = MaterialTheme.typography.labelSmall,
                        fontWeight = FontWeight.Bold,
                        color = if (backendConnected) StatusOpenColor else StatusFailedColor,
                        modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp)
                    )
                }
                IconButton(onClick = onRefreshDiagnostics, modifier = Modifier.size(32.dp)) {
                    Icon(
                        imageVector = Icons.Filled.Refresh,
                        contentDescription = "Refresh diagnostics",
                        modifier = Modifier.size(18.dp)
                    )
                }
            }
        }
    ) {
        val bmsHealth = providers["bms"] ?: ProviderHealthDTO(provider = "bms", rateLimitPerMin = 18)
        val districtHealth = providers["district"] ?: ProviderHealthDTO(provider = "district")

        ProviderDiagnosticsCard(
            health = bmsHealth,
            cookieValue = bmsCookieOverride,
            isSavingCookie = isSavingCookie,
            nowMs = nowMs,
            onCookieChange = onBmsCookieChange,
            onSaveCookie = { onSaveCookieOverride("bms", bmsCookieOverride) }
        )

        ProviderDiagnosticsCard(
            health = districtHealth,
            cookieValue = districtCookieOverride,
            isSavingCookie = isSavingCookie,
            nowMs = nowMs,
            onCookieChange = onDistrictCookieChange,
            onSaveCookie = { onSaveCookieOverride("district", districtCookieOverride) }
        )
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ProviderDiagnosticsCard(
    health: ProviderHealthDTO,
    cookieValue: String,
    isSavingCookie: Boolean,
    nowMs: Long,
    onCookieChange: (String) -> Unit,
    onSaveCookie: () -> Unit
) {
    val isBms = health.provider.equals("bms", ignoreCase = true)
    val title = if (isBms) "BookMyShow" else "District"
    val cooldownRemainingSec = ((health.cooldownUntilMs - nowMs) / 1000L).coerceAtLeast(0L)

    Surface(
        shape = RoundedCornerShape(12.dp),
        color = MaterialTheme.colorScheme.surfaceContainerHigh,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = Modifier.fillMaxWidth()
    ) {
        Column(
            modifier = Modifier.padding(12.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                ProviderChip(provider = health.provider)
                Text(
                    text = title,
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.Bold,
                    modifier = Modifier.weight(1f)
                )
                val throttleColor = if (health.throttleMultiplier > 1.05) StatusRetryingColor else StatusOpenColor
                InfoPill(
                    text = "Throttle ${String.format(Locale.US, "%.1fx", health.throttleMultiplier)}"
                )
                if (health.lastHttpStatus > 0) {
                    Surface(
                        shape = RoundedCornerShape(6.dp),
                        color = httpStatusColor(health.lastHttpStatus).copy(alpha = 0.16f)
                    ) {
                        Text(
                            text = "HTTP ${health.lastHttpStatus}",
                            style = MaterialTheme.typography.labelSmall,
                            fontWeight = FontWeight.Bold,
                            color = httpStatusColor(health.lastHttpStatus),
                            modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.dp)
                        )
                    }
                } else {
                    Text(
                        text = "Throttle OK",
                        style = MaterialTheme.typography.labelSmall,
                        color = throttleColor
                    )
                }
            }

            if (isBms && health.rateLimitPerMin > 0) {
                val ratio = (health.tokensRemaining / health.rateLimitPerMin.toDouble())
                    .toFloat()
                    .coerceIn(0f, 1f)
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = "Token bucket",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                        Text(
                            text = "${String.format(Locale.US, "%.1f", health.tokensRemaining)} / ${health.rateLimitPerMin} req/min",
                            style = MaterialTheme.typography.labelSmall,
                            fontWeight = FontWeight.SemiBold
                        )
                    }
                    LinearProgressIndicator(
                        progress = { ratio },
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(6.dp)
                    )
                }
            }

            if (cooldownRemainingSec > 0L) {
                Surface(
                    shape = RoundedCornerShape(8.dp),
                    color = StatusRetryingColor.copy(alpha = 0.16f),
                    border = BorderStroke(1.dp, StatusRetryingColor.copy(alpha = 0.45f)),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Filled.Warning,
                            contentDescription = null,
                            tint = StatusRetryingColor,
                            modifier = Modifier.size(16.dp)
                        )
                        Text(
                            text = "Cooldown active: ${formatDurationSec(cooldownRemainingSec)} remaining",
                            style = MaterialTheme.typography.labelMedium,
                            fontWeight = FontWeight.SemiBold,
                            color = StatusRetryingColor
                        )
                    }
                }
            }

            if (health.recentStatuses.isNotEmpty()) {
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    Text(
                        text = "Recent:",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.align(Alignment.CenterVertically)
                    )
                    health.recentStatuses.forEach { code ->
                        val color = httpStatusColor(code)
                        Surface(
                            shape = RoundedCornerShape(6.dp),
                            color = color.copy(alpha = 0.15f)
                        ) {
                            Text(
                                text = code.toString(),
                                style = MaterialTheme.typography.labelSmall,
                                fontWeight = FontWeight.SemiBold,
                                color = color,
                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                            )
                        }
                    }
                }
            }

            if (health.lastError.isNotBlank()) {
                Text(
                    text = "Last error: ${health.lastError}",
                    style = MaterialTheme.typography.bodySmall,
                    color = StatusFailedColor
                )
            }

            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)

            OutlinedTextField(
                value = cookieValue,
                onValueChange = onCookieChange,
                label = {
                    Text(
                        if (health.hasCookieOverride) "Cookie Override (active)"
                        else "Cookie Override (optional)"
                    )
                },
                placeholder = { Text("Paste Cookie header value...") },
                singleLine = true,
                modifier = Modifier.fillMaxWidth()
            )
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.End
            ) {
                OutlinedButton(
                    onClick = onSaveCookie,
                    enabled = !isSavingCookie
                ) {
                    Text("Save ${if (isBms) "BMS" else "District"} Cookie")
                }
            }
        }
    }
}

private fun httpStatusColor(code: Int) = when (code) {
    in 200..299 -> StatusOpenColor
    429 -> StatusRetryingColor
    else -> StatusFailedColor
}

private fun formatUptime(uptimeSec: Long): String {
    if (uptimeSec <= 0L) return "0m"
    val days = uptimeSec / 86_400L
    val hours = (uptimeSec % 86_400L) / 3600L
    val mins = (uptimeSec % 3600L) / 60L
    return buildString {
        if (days > 0L) append("${days}d ")
        if (hours > 0L || days > 0L) append("${hours}h ")
        append("${mins}m")
    }
}

private fun formatDurationSec(totalSec: Long): String {
    val hours = totalSec / 3600L
    val mins = (totalSec % 3600L) / 60L
    val secs = totalSec % 60L
    return when {
        hours > 0L -> "${hours}h ${mins}m ${secs}s"
        mins > 0L -> "${mins}m ${secs}s"
        else -> "${secs}s"
    }
}

@Preview(showBackground = true)
@Composable
private fun SettingsScreenPreview() {
    MySeatTheme {
        SettingsScreen(
            state = SettingsUiState(
                backendUrl = "https://myseat.duckdns.org",
                bearerToken = "ms_live_secret_token",
                connectionTestSuccess = true,
                connectionTestMessage = "Connected (uptime 3d 14h)",
                homeCity = PreviewFixtures.presetCities.first(),
                defaultRules = SeatRules(minAdjacent = 2, skipFrontRows = 2, bestsellerOnly = false),
                backendConnected = true,
                uptimeSec = 310_920L,
                providers = PreviewFixtures.sampleProvidersCooldown,
                nowMs = PreviewFixtures.previewNowMs
            ),
            onNavigateBack = {},
            onBackendUrlChange = {},
            onBearerTokenChange = {},
            onTestConnection = {},
            onHomeCityChange = {},
            onDefaultRulesChange = {},
            onRefreshDiagnostics = {},
            onBmsCookieChange = {},
            onDistrictCookieChange = {},
            onSaveCookieOverride = { _, _ -> }
        )
    }
}
