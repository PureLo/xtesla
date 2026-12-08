package store

import (
	"context"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
)

type FootprintPlace struct {
	Province string
	City     string
	District string
}

type FootprintPlaceResolver func(
	ctx context.Context,
	latitude,
	longitude float64,
) (FootprintPlace, bool)

type footprintResolveKey struct {
	latitude  float64
	longitude float64
}

func (s *Store) Footprints(
	ctx context.Context,
	carID int,
	resolve FootprintPlaceResolver,
) (Footprints, error) {
	result := Footprints{
		Provinces: make([]FootprintProvince, 0, 16),
	}

	if err := s.pool.QueryRow(ctx, `
		SELECT
			count(*),
			coalesce(sum(distance), 0),
			min(start_date),
			max(start_date)
		FROM drives
		WHERE car_id = $1`, carID).Scan(
		&result.Summary.TotalDrives,
		&result.Summary.DistanceKM,
		&result.Summary.FirstDriveAt,
		&result.Summary.LastDriveAt,
	); err != nil {
		return Footprints{}, err
	}

	provinces, err := s.footprintProvinces(ctx, carID, resolve)
	if err != nil {
		return Footprints{}, err
	}
	result.Provinces = provinces
	result.Summary.ProvinceCount = len(provinces)
	for _, province := range provinces {
		result.Summary.CityCount += len(province.Cities)
	}

	return result, nil
}

func (s *Store) footprintProvinces(
	ctx context.Context,
	carID int,
	resolve FootprintPlaceResolver,
) ([]FootprintProvince, error) {
	rows, err := s.pool.Query(ctx, `
		WITH endpoints AS (
			SELECT
				d.start_date AS visited_at,
				d.start_address_id AS address_id,
				sp.latitude::float8 AS latitude,
				sp.longitude::float8 AS longitude
			FROM drives d
			JOIN positions sp ON sp.id = d.start_position_id
			WHERE d.car_id = $1
			UNION ALL
			SELECT
				coalesce(d.end_date, d.start_date),
				d.end_address_id,
				ep.latitude::float8,
				ep.longitude::float8
			FROM drives d
			JOIN positions ep ON ep.id = d.end_position_id
			WHERE d.car_id = $1
		)
		SELECT
			e.visited_at,
			a.state,
			a.city,
			a.county,
			a.display_name,
			a.latitude::float8,
			a.longitude::float8,
			e.latitude,
			e.longitude
		FROM endpoints e
		LEFT JOIN addresses a ON a.id = e.address_id
		ORDER BY e.visited_at DESC`, carID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type cityAccumulator struct {
		visitDays    map[string]struct{}
		lastVisited  time.Time
		latitudeSum  float64
		longitudeSum float64
		pointCount   int
	}
	type provinceAccumulator struct {
		cities map[string]*cityAccumulator
	}

	type endpoint struct {
		visitedAt   time.Time
		state       *string
		rawCityName *string
		countyName  *string
		displayName *string
		addressLat  *float64
		addressLng  *float64
		positionLat *float64
		positionLng *float64
	}

	endpoints := make([]endpoint, 0, 1024)
	resolveKeys := make(map[footprintResolveKey]struct{})
	for rows.Next() {
		var (
			item endpoint
		)
		if err := rows.Scan(
			&item.visitedAt,
			&item.state,
			&item.rawCityName,
			&item.countyName,
			&item.displayName,
			&item.addressLat,
			&item.addressLng,
			&item.positionLat,
			&item.positionLng,
		); err != nil {
			return nil, err
		}
		endpoints = append(endpoints, item)
		if stringValue(item.state) == "" &&
			stringValue(item.rawCityName) == "" &&
			stringValue(item.countyName) == "" &&
			stringValue(item.displayName) == "" &&
			item.positionLat != nil && item.positionLng != nil {
			resolveKeys[makeResolveKey(
				*item.positionLat,
				*item.positionLng,
			)] = struct{}{}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	resolvedPlaces := make(map[footprintResolveKey]FootprintPlace)
	if resolve != nil && len(resolveKeys) > 0 {
		var (
			mu       sync.Mutex
			wait     sync.WaitGroup
			maxTasks = 3
		)
		slots := make(chan struct{}, maxTasks)
		for key := range resolveKeys {
			key := key
			wait.Add(1)
			go func() {
				defer wait.Done()
				slots <- struct{}{}
				defer func() { <-slots }()
				place, ok := resolvePlace(ctx, resolve, key)
				if !ok {
					return
				}
				mu.Lock()
				resolvedPlaces[key] = place
				mu.Unlock()
			}()
		}
		wait.Wait()
	}

	provinceByName := make(map[string]*provinceAccumulator)
	for _, item := range endpoints {
		provinceName := stringValue(item.state)
		rawCity := firstNonEmpty(
			stringValue(item.rawCityName),
			stringValue(item.countyName),
		)
		displayNameValue := stringValue(item.displayName)
		latitude := item.addressLat
		longitude := item.addressLng
		if latitude == nil || longitude == nil {
			latitude = item.positionLat
			longitude = item.positionLng
		}
		if provinceName == "" && rawCity == "" && displayNameValue == "" {
			if item.positionLat == nil || item.positionLng == nil {
				continue
			}
			key := makeResolveKey(*item.positionLat, *item.positionLng)
			place, ok := resolvedPlaces[key]
			if !ok {
				continue
			}
			provinceName = place.Province
			rawCity = firstNonEmpty(place.City, place.District)
			latitude = item.positionLat
			longitude = item.positionLng
		}
		if provinceName == "" {
			provinceName = "未知省份"
		}
		cityName := deriveCityName(provinceName, rawCity, displayNameValue)
		if cityName == "" {
			cityName = "未知城市"
		}
		province, ok := provinceByName[provinceName]
		if !ok {
			province = &provinceAccumulator{
				cities: make(map[string]*cityAccumulator),
			}
			provinceByName[provinceName] = province
		}
		city, ok := province.cities[cityName]
		if !ok {
			city = &cityAccumulator{visitDays: make(map[string]struct{})}
			province.cities[cityName] = city
		}
		city.visitDays[item.visitedAt.In(s.loc).Format("2006-01-02")] = struct{}{}
		if item.visitedAt.After(city.lastVisited) {
			city.lastVisited = item.visitedAt
		}
		if latitude != nil && longitude != nil {
			city.latitudeSum += *latitude
			city.longitudeSum += *longitude
			city.pointCount++
		}
	}

	provinces := make([]FootprintProvince, 0, len(provinceByName))
	for provinceName, province := range provinceByName {
		cities := make([]FootprintCity, 0, len(province.cities))
		for cityName, city := range province.cities {
			lastVisited := normalizeTime(city.lastVisited)
			item := FootprintCity{
				Name:        cityName,
				Visits:      len(city.visitDays),
				LastVisited: &lastVisited,
			}
			if city.pointCount > 0 {
				latitude := city.latitudeSum / float64(city.pointCount)
				longitude := city.longitudeSum / float64(city.pointCount)
				item.Latitude = &latitude
				item.Longitude = &longitude
			}
			cities = append(cities, item)
		}
		sort.SliceStable(cities, func(i, j int) bool {
			return cityLastVisited(cities[i]).After(cityLastVisited(cities[j]))
		})
		provinces = append(provinces, FootprintProvince{
			Name:   provinceName,
			Cities: cities,
		})
	}
	sort.SliceStable(provinces, func(i, j int) bool {
		return provinceLastVisited(provinces[i]).After(provinceLastVisited(provinces[j]))
	})
	return provinces, nil
}

func resolvePlace(
	ctx context.Context,
	resolve FootprintPlaceResolver,
	key footprintResolveKey,
) (FootprintPlace, bool) {
	for attempt := 0; attempt < 3; attempt++ {
		if place, ok := resolve(ctx, key.latitude, key.longitude); ok {
			return place, true
		}
		select {
		case <-ctx.Done():
			return FootprintPlace{}, false
		case <-time.After(time.Duration(attempt+1) * 150 * time.Millisecond):
		}
	}
	return FootprintPlace{}, false
}

func makeResolveKey(latitude, longitude float64) footprintResolveKey {
	return footprintResolveKey{
		latitude:  math.Round(latitude*100) / 100,
		longitude: math.Round(longitude*100) / 100,
	}
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func deriveCityName(province, fallback, displayName string) string {
	switch province {
	case "北京市", "上海市", "天津市", "重庆市":
		return province
	}
	parts := strings.Split(displayName, ",")
	for index := len(parts) - 1; index >= 0; index-- {
		if strings.TrimSpace(parts[index]) != province {
			continue
		}
		if index > 0 {
			if city := strings.TrimSpace(parts[index-1]); city != "" {
				return city
			}
		}
		break
	}
	return fallback
}

func cityLastVisited(city FootprintCity) time.Time {
	if city.LastVisited == nil {
		return time.Time{}
	}
	return *city.LastVisited
}

func provinceLastVisited(province FootprintProvince) time.Time {
	var latest time.Time
	for _, city := range province.Cities {
		if visited := cityLastVisited(city); visited.After(latest) {
			latest = visited
		}
	}
	return latest
}
