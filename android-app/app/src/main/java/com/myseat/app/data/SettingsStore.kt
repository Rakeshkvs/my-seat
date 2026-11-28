package com.myseat.app.data

import android.content.Context
import com.myseat.app.model.SeatRules
import java.util.Locale

fun theaterFavoriteKey(name: String): String = name.trim().lowercase(Locale.US)

data class AppSettings(
    val backendUrl: String = DEFAULT_BACKEND_URL,
    val bearerToken: String = "",
    val homeCityName: String = DEFAULT_HOME_CITY_NAME,
    val homeCitySlug: String = DEFAULT_HOME_CITY_SLUG,
    val homeCityId: Int = DEFAULT_HOME_CITY_ID,
    val homeRegionCode: String = DEFAULT_HOME_REGION_CODE,
    val defaultRules: SeatRules = SeatRules(
        minAdjacent = DEFAULT_MIN_ADJACENT,
        skipFrontRows = DEFAULT_SKIP_FRONT_ROWS,
        bestsellerOnly = DEFAULT_BESTSELLER_ONLY
    ),
    val cachedFcmToken: String = "",
    val favoriteTheaters: Set<String> = emptySet()
) {
    companion object {
        const val DEFAULT_BACKEND_URL = "https://myseat.example.com"
        const val DEFAULT_HOME_CITY_NAME = "Hyderabad"
        const val DEFAULT_HOME_CITY_SLUG = "hyderabad"
        const val DEFAULT_HOME_CITY_ID = 12
        const val DEFAULT_HOME_REGION_CODE = "HYD"
        const val DEFAULT_MIN_ADJACENT = 2
        const val DEFAULT_SKIP_FRONT_ROWS = 2
        const val DEFAULT_BESTSELLER_ONLY = false
    }
}

class SettingsStore(context: Context) {
    private val prefs = context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    fun load(): AppSettings {
        val backendUrl = prefs.getString(KEY_BACKEND_URL, AppSettings.DEFAULT_BACKEND_URL)
            ?: AppSettings.DEFAULT_BACKEND_URL
        val bearerToken = prefs.getString(KEY_BEARER_TOKEN, "") ?: ""
        val cityName = prefs.getString(KEY_HOME_CITY_NAME, AppSettings.DEFAULT_HOME_CITY_NAME)
            ?: AppSettings.DEFAULT_HOME_CITY_NAME
        val citySlug = prefs.getString(KEY_HOME_CITY_SLUG, AppSettings.DEFAULT_HOME_CITY_SLUG)
            ?: AppSettings.DEFAULT_HOME_CITY_SLUG
        val cityId = prefs.getInt(KEY_HOME_CITY_ID, AppSettings.DEFAULT_HOME_CITY_ID)
        val regionCode = prefs.getString(KEY_HOME_REGION_CODE, AppSettings.DEFAULT_HOME_REGION_CODE)
            ?: AppSettings.DEFAULT_HOME_REGION_CODE
        val minAdjacent = prefs.getInt(KEY_RULE_MIN_ADJACENT, AppSettings.DEFAULT_MIN_ADJACENT)
        val skipFrontRows = prefs.getInt(KEY_RULE_SKIP_FRONT_ROWS, AppSettings.DEFAULT_SKIP_FRONT_ROWS)
        val bestsellerOnly = prefs.getBoolean(KEY_RULE_BESTSELLER_ONLY, AppSettings.DEFAULT_BESTSELLER_ONLY)
        val cachedFcmToken = prefs.getString(KEY_CACHED_FCM_TOKEN, "") ?: ""
        val favoriteTheaters = prefs.getStringSet(KEY_FAVORITE_THEATERS, emptySet())
            ?.map { theaterFavoriteKey(it) }
            ?.filter { it.isNotEmpty() }
            ?.toSet()
            ?: emptySet()

        return AppSettings(
            backendUrl = backendUrl,
            bearerToken = bearerToken,
            homeCityName = cityName,
            homeCitySlug = citySlug,
            homeCityId = cityId,
            homeRegionCode = regionCode,
            defaultRules = SeatRules(
                minAdjacent = minAdjacent,
                skipFrontRows = skipFrontRows,
                bestsellerOnly = bestsellerOnly
            ),
            cachedFcmToken = cachedFcmToken,
            favoriteTheaters = favoriteTheaters
        )
    }

    fun save(settings: AppSettings) {
        val normalizedFavorites = settings.favoriteTheaters
            .map { theaterFavoriteKey(it) }
            .filter { it.isNotEmpty() }
            .toHashSet()
        prefs.edit()
            .putString(KEY_BACKEND_URL, settings.backendUrl.trim())
            .putString(KEY_BEARER_TOKEN, settings.bearerToken.trim())
            .putString(KEY_HOME_CITY_NAME, settings.homeCityName.trim())
            .putString(KEY_HOME_CITY_SLUG, settings.homeCitySlug.trim())
            .putInt(KEY_HOME_CITY_ID, settings.homeCityId)
            .putString(KEY_HOME_REGION_CODE, settings.homeRegionCode.trim())
            .putInt(KEY_RULE_MIN_ADJACENT, settings.defaultRules.minAdjacent)
            .putInt(KEY_RULE_SKIP_FRONT_ROWS, settings.defaultRules.skipFrontRows)
            .putBoolean(KEY_RULE_BESTSELLER_ONLY, settings.defaultRules.bestsellerOnly)
            .putString(KEY_CACHED_FCM_TOKEN, settings.cachedFcmToken)
            .putStringSet(KEY_FAVORITE_THEATERS, normalizedFavorites)
            .apply()
    }

    fun saveFcmToken(token: String) {
        prefs.edit().putString(KEY_CACHED_FCM_TOKEN, token).apply()
    }

    fun saveFavoriteTheaters(favorites: Set<String>) {
        val normalizedFavorites = favorites
            .map { theaterFavoriteKey(it) }
            .filter { it.isNotEmpty() }
            .toHashSet()
        prefs.edit().putStringSet(KEY_FAVORITE_THEATERS, normalizedFavorites).apply()
    }

    private companion object {
        const val PREFS_NAME = "my_seat_settings"
        const val KEY_BACKEND_URL = "backend_url"
        const val KEY_BEARER_TOKEN = "bearer_token"
        const val KEY_HOME_CITY_NAME = "home_city_name"
        const val KEY_HOME_CITY_SLUG = "home_city_slug"
        const val KEY_HOME_CITY_ID = "home_city_id"
        const val KEY_HOME_REGION_CODE = "home_region_code"
        const val KEY_RULE_MIN_ADJACENT = "rule_min_adjacent"
        const val KEY_RULE_SKIP_FRONT_ROWS = "rule_skip_front_rows"
        const val KEY_RULE_BESTSELLER_ONLY = "rule_bestseller_only"
        const val KEY_CACHED_FCM_TOKEN = "cached_fcm_token"
        const val KEY_FAVORITE_THEATERS = "favorite_theaters"
    }
}
