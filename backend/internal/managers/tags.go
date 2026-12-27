package managers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"od/internal/models"
	"od/internal/parse"
	"od/internal/postgres"
)

// TagsManager keeps the enabled tags and their last values in memory and stores the values the
// devices and the API hand it.
type TagsManager struct {
	db    *postgres.DB
	debug bool // keep the values in memory only, write nothing to the tag value tables

	reload sync.Mutex   // one load from the database at a time, so an older row never replaces a newer one
	mutex  sync.RWMutex // tags is replaced or appended to, never changed in place, while handlers read it
	tags   []*models.Tag
	loaded map[int]models.TagValue // see LoadedValue; replaced by Start, never changed in place

	countMutex sync.Mutex // see totalFloats
	floatCount int
	countedAt  time.Time

	// onValue is told the id of a tag that got a float or boolean value (the automations), when set
	onValue func(tagID int)
	// onTagsChanged is told the id of a device whose tags changed (the devices), when set
	onTagsChanged func(ctx context.Context, deviceID int)
}

// NewTagsManager builds the manager
func NewTagsManager(db *postgres.DB, debug bool) *TagsManager {
	return &TagsManager{db: db, debug: debug, tags: []*models.Tag{}}
}

// readTags returns the tags with their last values; where is empty or a WHERE on the tag table t
func (manager *TagsManager) readTags(ctx context.Context, where string, args ...any) ([]*models.Tag, error) {
	query := `
      SELECT
        t.id, t.name, t.type, t.value_type, t.value_storage, t.config, t.device_id, t.periodicity_count, t.expires_in, t.enabled, t.display_in,
        f.time AS float_time, f.value AS float_value,
        b.time AS bool_time, b.value AS bool_value,
        l.time AS loc_time, l.latitude, l.longitude, l.accuracy, l.altitude, l.speed
      FROM public.tag t
      LEFT JOIN LATERAL (
        SELECT time, value FROM tagvaluefloat WHERE tag_id = t.id ORDER BY time DESC LIMIT 1
      ) f ON t.value_type = 'tagvaluefloat'
      LEFT JOIN LATERAL (
        SELECT time, value FROM tagvalueboolean WHERE tag_id = t.id ORDER BY time DESC LIMIT 1
      ) b ON t.value_type = 'tagvalueboolean'
      LEFT JOIN LATERAL (
        SELECT time, latitude, longitude, accuracy, altitude, speed FROM tagvaluelocation WHERE tag_id = t.id ORDER BY time DESC LIMIT 1
      ) l ON t.value_type = 'tagvaluelocation'
    ` + where
	var rows []struct {
		tagRow
		lastValueRow
	}
	if err := manager.db.QueryInto(ctx, &rows, query, args...); err != nil {
		return nil, err
	}
	tags := make([]*models.Tag, 0, len(rows))
	for _, row := range rows {
		tag := row.tag()
		if value := row.lastValue(tag); value != nil {
			tag.SetLatestValue(value)
		}
		tags = append(tags, tag)
	}
	return tags, nil
}

// Start loads the enabled tags and their last values from the database
func (manager *TagsManager) Start(ctx context.Context) error {
	manager.reload.Lock()
	defer manager.reload.Unlock()

	rows, err := manager.readTags(ctx, "")
	if err != nil {
		return fmt.Errorf("loading tags: %w", err)
	}

	tags := []*models.Tag{}
	loaded := map[int]models.TagValue{}
	for _, tag := range rows {
		if !tag.Enabled {
			slog.Info("tag disabled, skipped", "tag", tag.Name)
			continue
		}
		tags = append(tags, tag)
		loaded[tag.ID] = tag.GetLatestValue()
	}

	manager.mutex.Lock()
	manager.tags = tags
	manager.loaded = loaded
	manager.mutex.Unlock()
	slog.Info("tags loaded", "count", len(tags))
	return nil
}

// reloadTag brings the tag in memory up to date with its row, then has the devices it belongs or
// belonged to restarted. A failure is only logged: the change is already saved.
func (manager *TagsManager) reloadTag(ctx context.Context, tagID int) {
	manager.reload.Lock()
	rows, err := manager.readTags(ctx, "WHERE t.id = $1", tagID)
	if err != nil {
		manager.reload.Unlock()
		slog.Error("reloading the tag failed, it keeps its old settings", "id", tagID, "err", err)
		return
	}

	deviceIDs := map[int]bool{}
	manager.mutex.Lock()
	tags := make([]*models.Tag, 0, len(manager.tags)+1)
	for _, tag := range manager.tags {
		if tag.ID != tagID {
			tags = append(tags, tag)
			continue
		}
		deviceIDs[tag.DeviceID] = true
		// not every value is stored, so the one in memory may be newer
		if last := tag.GetLatestValue(); last != nil && len(rows) > 0 && rows[0].ValueType == tag.ValueType {
			rows[0].SetLatestValue(last)
		}
	}
	if len(rows) > 0 && rows[0].Enabled {
		deviceIDs[rows[0].DeviceID] = true
		tags = append(tags, rows[0])
	}
	manager.tags = tags
	manager.mutex.Unlock()
	manager.reload.Unlock()

	delete(deviceIDs, 0) // no device
	if manager.onTagsChanged != nil {
		for deviceID := range deviceIDs {
			manager.onTagsChanged(ctx, deviceID)
		}
	}
}

// Stop forgets the tags
func (manager *TagsManager) Stop() {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	manager.tags = []*models.Tag{}
}

// tagRow is a row of the tag table; the nullable columns are pointers
type tagRow struct {
	ID               int      `db:"id"`
	Name             string   `db:"name"`
	Type             *string  `db:"type"`
	ValueType        *string  `db:"value_type"`
	ValueStorage     *string  `db:"value_storage"`
	Config           *string  `db:"config"`
	DeviceID         *int     `db:"device_id"`
	PeriodicityCount *int     `db:"periodicity_count"`
	ExpiresIn        *int     `db:"expires_in"`
	Enabled          *bool    `db:"enabled"`
	DisplayIn        []string `db:"display_in"`

	// only in ReadTagsFromDB (LEFT JOIN with the device table)
	DeviceName        *string `db:"device_name"`
	DevicePeriodicity *string `db:"device_periodicity"`
}

// tag builds the Tag. A NULL column is the zero value.
func (row *tagRow) tag() *models.Tag {
	tag := &models.Tag{
		ID:                row.ID,
		Name:              row.Name,
		Type:              orZero(row.Type),
		ValueType:         orZero(row.ValueType),
		ValueStorage:      orZero(row.ValueStorage),
		Config:            orZero(row.Config),
		DeviceID:          orZero(row.DeviceID),
		PeriodicityCount:  orZero(row.PeriodicityCount),
		ExpiresIn:         orZero(row.ExpiresIn),
		Enabled:           orZero(row.Enabled),
		DisplayIn:         row.DisplayIn,
		DeviceName:        orZero(row.DeviceName),
		DevicePeriodicity: orZero(row.DevicePeriodicity),
	}
	tag.DisplayIn = displayInOrEmpty(tag)
	return tag
}

func orZero[T any](pointer *T) T {
	if pointer == nil {
		var zero T
		return zero
	}
	return *pointer
}

// lastValueRow is the newest value of a tag, in the columns of its value type (see readTags); the
// others are NULL
type lastValueRow struct {
	FloatTime  *time.Time `db:"float_time"`
	FloatValue *float64   `db:"float_value"`
	BoolTime   *time.Time `db:"bool_time"`
	BoolValue  *bool      `db:"bool_value"`
	LocTime    *time.Time `db:"loc_time"`
	Latitude   *float64   `db:"latitude"`
	Longitude  *float64   `db:"longitude"`
	Accuracy   *float64   `db:"accuracy"`
	Altitude   *float64   `db:"altitude"`
	Speed      *float64   `db:"speed"`
}

// lastValue builds the value of the tag, or nil when it never had one
func (row *lastValueRow) lastValue(tag *models.Tag) models.TagValue {
	switch {
	case row.FloatTime != nil:
		return models.NewTagValueFloat(tag.ID, *row.FloatTime, orZero(row.FloatValue))
	case row.BoolTime != nil:
		return models.NewTagValueBoolean(tag.ID, *row.BoolTime, orZero(row.BoolValue))
	case row.LocTime != nil:
		return &models.TagValueLocation{
			TagID:     tag.ID,
			Latitude:  orZero(row.Latitude),
			Longitude: orZero(row.Longitude),
			Accuracy:  row.Accuracy,
			Altitude:  row.Altitude,
			Speed:     row.Speed,
			Time:      *row.LocTime,
		}
	}
	return nil
}

// OnTagValue sets the function told about every float and boolean value; call it before Start
func (manager *TagsManager) OnTagValue(onValue func(tagID int)) {
	manager.onValue = onValue
}

// OnTagsChanged sets the function told about the devices whose tags were edited; call it before Start
func (manager *TagsManager) OnTagsChanged(onTagsChanged func(ctx context.Context, deviceID int)) {
	manager.onTagsChanged = onTagsChanged
}

// Tags returns the enabled tags
func (manager *TagsManager) Tags() []*models.Tag {
	manager.mutex.RLock()
	defer manager.mutex.RUnlock()
	return manager.tags
}

// TagsByDeviceID returns the enabled tags of a device
func (manager *TagsManager) TagsByDeviceID(deviceID int) []*models.Tag {
	manager.mutex.RLock()
	defer manager.mutex.RUnlock()

	result := []*models.Tag{}
	for _, tag := range manager.tags {
		if tag.DeviceID == deviceID {
			result = append(result, tag)
		}
	}
	return result
}

// LoadedValue is the value the tag had when Start read it, before any device was polled; nil for none
func (manager *TagsManager) LoadedValue(tagID int) models.TagValue {
	manager.mutex.RLock()
	defer manager.mutex.RUnlock()
	return manager.loaded[tagID]
}

func (manager *TagsManager) findTag(tagID int) *models.Tag {
	manager.mutex.RLock()
	defer manager.mutex.RUnlock()

	for _, tag := range manager.tags {
		if tag.ID == tagID {
			return tag
		}
	}
	return nil
}

// Tag returns the tag from memory, or loads it from the database (and keeps it) when it is not
// there yet. A missing or disabled tag is ErrNotFound.
func (manager *TagsManager) Tag(ctx context.Context, tagID int) (*models.Tag, error) {
	if tag := manager.findTag(tagID); tag != nil {
		return tag, nil
	}

	manager.reload.Lock()
	defer manager.reload.Unlock()
	if tag := manager.findTag(tagID); tag != nil {
		return tag, nil // loaded by another request in the meantime
	}
	rows, err := manager.readTags(ctx, "WHERE t.id = $1", tagID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || !rows[0].Enabled {
		return nil, ErrNotFound
	}
	tag := rows[0]

	manager.mutex.Lock()
	manager.tags = append(manager.tags, tag)
	manager.mutex.Unlock()
	slog.Info("tag loaded from the database on a cache miss", "tag", tag.Name, "id", tagID)
	return tag, nil
}

const tagColumns = "name, type, value_type, value_storage, config, device_id, periodicity_count, expires_in, enabled, display_in"

// CreateTagInDB saves a new tag and puts it in use
func (manager *TagsManager) CreateTagInDB(ctx context.Context, tag *models.Tag) (*models.Tag, error) {
	query := "INSERT INTO public.tag (" + tagColumns + ") VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING *"
	var rows []tagRow
	err := manager.db.QueryInto(ctx, &rows, query, tag.Name, tag.Type, tag.ValueType, tag.ValueStorage, tag.Config, deviceIDOrNull(tag), tag.PeriodicityCount, tag.ExpiresIn, tag.Enabled, displayInOrEmpty(tag))
	if err != nil {
		return nil, unknownDevice(err, tag)
	}
	return manager.saved(ctx, rows[0]), nil
}

// ReadTagsFromDB returns every tag, also the disabled ones, with the name and periodicity of its device
func (manager *TagsManager) ReadTagsFromDB(ctx context.Context) ([]*models.Tag, error) {
	var rows []tagRow
	err := manager.db.QueryInto(ctx, &rows, "SELECT t.*, d.name AS device_name, d.periodicity AS device_periodicity FROM public.tag t LEFT JOIN public.device d ON d.id = t.device_id ORDER BY t.id")
	if err != nil {
		return nil, err
	}
	tags := make([]*models.Tag, 0, len(rows))
	for _, row := range rows {
		tags = append(tags, row.tag())
	}
	return tags, nil
}

// UpdateTagInDB saves the tag and puts the change in use
func (manager *TagsManager) UpdateTagInDB(ctx context.Context, id int, tag *models.Tag) (*models.Tag, error) {
	query := `UPDATE public.tag
		SET name = $1, type = $2, value_type = $3, value_storage = $4, config = $5, device_id = $6, periodicity_count = $7, expires_in = $8, enabled = $9, display_in = $10
		WHERE id = $11 RETURNING *`
	var rows []tagRow
	err := manager.db.QueryInto(ctx, &rows, query, tag.Name, tag.Type, tag.ValueType, tag.ValueStorage, tag.Config, deviceIDOrNull(tag), tag.PeriodicityCount, tag.ExpiresIn, tag.Enabled, displayInOrEmpty(tag), id)
	if err != nil {
		return nil, unknownDevice(err, tag)
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return manager.saved(ctx, rows[0]), nil
}

// saved puts a row that was just written in use and returns it as a tag
func (manager *TagsManager) saved(ctx context.Context, row tagRow) *models.Tag {
	tag := row.tag()
	manager.reloadTag(context.WithoutCancel(ctx), tag.ID) // even when the client is gone
	return tag
}

// unknownDevice turns the foreign key error of a device id that does not exist into ErrInvalid
func unknownDevice(err error, tag *models.Tag) error {
	var pgError *pgconn.PgError
	if errors.As(err, &pgError) && pgError.Code == "23503" {
		return fmt.Errorf("%w: device %d does not exist", ErrInvalid, tag.DeviceID)
	}
	return err
}

// deviceIDOrNull stores NULL when no device id was given (the device_id column is a foreign key)
func deviceIDOrNull(tag *models.Tag) any {
	if tag.DeviceID == 0 {
		return nil
	}
	return tag.DeviceID
}

func displayInOrEmpty(tag *models.Tag) []string {
	if tag.DisplayIn == nil {
		return []string{}
	}
	return tag.DisplayIn
}

// SaveTagValueByTagID stores a value received by the API
func (manager *TagsManager) SaveTagValueByTagID(ctx context.Context, tagID int, value any, at time.Time) error {
	tag, err := manager.Tag(ctx, tagID)
	if err != nil {
		return fmt.Errorf("tag %d: %w", tagID, err)
	}
	return manager.SaveTagValue(ctx, tag, value, at, true)
}

// maxClockSkew is how far in the future a value may be dated. A later date would hide every real
// value until then.
const maxClockSkew = 5 * time.Minute

// SaveTagValue converts the value to the type of the tag, keeps it as the last value of the tag
// and, when store is set (and not in debug mode), writes it to the database
func (manager *TagsManager) SaveTagValue(ctx context.Context, tag *models.Tag, value any, at time.Time, store bool) error {
	if at.After(time.Now().Add(maxClockSkew)) {
		return fmt.Errorf("%w: tag %s: the time %s is in the future", ErrInvalid, tag.Name, at.Format(time.RFC3339))
	}
	switch tag.ValueType {
	case models.ValueTypeFloat:
		number, err := parse.Float(value)
		if err != nil {
			return fmt.Errorf("%w: tag %s: %w", ErrInvalid, tag.Name, err)
		}
		tag.SetLatestValue(models.NewTagValueFloat(tag.ID, at, number))
		// It tells the automations that a tag just got a new value, so any automation watching that tag is re-evaluated.
		if manager.onValue != nil {
			manager.onValue(tag.ID)
		}
		if !store || manager.debug {
			return nil
		}
		return manager.record(ctx, tag, number, at)

	case models.ValueTypeBoolean:
		boolean := parse.Bool(value)
		tag.SetLatestValue(models.NewTagValueBoolean(tag.ID, at, boolean))
		// It tells the automations that a tag just got a new value, so any automation watching that tag is re-evaluated.
		if manager.onValue != nil {
			manager.onValue(tag.ID)
		}
		if !store || manager.debug {
			return nil
		}
		return manager.record(ctx, tag, boolean, at)

	case models.ValueTypeLocation:
		location, isLocation := value.(*models.TagValueLocation)
		if !isLocation {
			return fmt.Errorf("%w: tag %s: value is not a location", ErrInvalid, tag.Name)
		}
		last := *location
		last.TagID = tag.ID
		last.Time = at
		tag.SetLatestValue(&last)
		if !store || manager.debug {
			return nil
		}
		return manager.recordLocation(ctx, tag, location, at)
	}
	return fmt.Errorf("%w: tag %s: unknown value type %q", ErrInvalid, tag.Name, tag.ValueType)
}

// record writes a float or boolean to the table of the tag, which its value type names: a new row
// (value_storage insert) or instead of the newest one (update)
func (manager *TagsManager) record(ctx context.Context, tag *models.Tag, value any, at time.Time) error {
	table := tag.ValueType
	var err error
	switch tag.ValueStorage {
	case models.StorageInsert:
		_, err = manager.db.Exec(ctx, "INSERT INTO "+table+" (tag_id, time, value) VALUES ($1, $2, $3) ON CONFLICT (tag_id, time) DO NOTHING", tag.ID, at, value)
	case models.StorageUpdate:
		err = manager.db.InTx(ctx, postgres.QueryTimeout, func(ctx context.Context, tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "DELETE FROM "+table+" WHERE tag_id = $1 AND time = (SELECT MAX(time) FROM "+table+" WHERE tag_id = $1)", tag.ID); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, "INSERT INTO "+table+" (tag_id, time, value) VALUES ($1, $2, $3) ON CONFLICT (tag_id, time) DO UPDATE SET value = EXCLUDED.value", tag.ID, at, value)
			return err
		})
	default:
		err = unknownStorage(tag)
	}
	if err != nil {
		return fmt.Errorf("tag %s: storing the value: %w", tag.Name, err)
	}
	slog.Info("value stored", "tag", tag.Name, "value", value, "time", at)
	return nil
}

func unknownStorage(tag *models.Tag) error {
	return fmt.Errorf("%w: unknown value storage %q", ErrInvalid, tag.ValueStorage)
}

func (manager *TagsManager) recordLocation(ctx context.Context, tag *models.Tag, location *models.TagValueLocation, at time.Time) error {
	insert := `INSERT INTO public.tagvaluelocation (tag_id, latitude, longitude, accuracy, altitude, speed, time) VALUES ($1, $2, $3, $4, $5, $6, $7)`
	args := []any{tag.ID, location.Latitude, location.Longitude, location.Accuracy, location.Altitude, location.Speed, at}

	if tag.ValueStorage != models.StorageInsert && tag.ValueStorage != models.StorageUpdate {
		return fmt.Errorf("tag %s: storing the location: %w", tag.Name, unknownStorage(tag))
	}
	stored := true
	err := manager.db.InTx(ctx, postgres.QueryTimeout, func(ctx context.Context, tx pgx.Tx) error {
		// The table has no unique constraint on (tag_id, time), so the locations of a tag are written
		// one at a time: this lock is held until the end of the transaction
		if _, err := tx.Exec(ctx, "SELECT 1 FROM public.tag WHERE id = $1 FOR NO KEY UPDATE", tag.ID); err != nil {
			return err
		}
		if tag.ValueStorage == models.StorageUpdate {
			updated, err := tx.Exec(ctx, `UPDATE public.tagvaluelocation SET latitude = $2, longitude = $3, accuracy = $4, altitude = $5, speed = $6, time = $7
				WHERE id = (SELECT id FROM public.tagvaluelocation WHERE tag_id = $1 ORDER BY time DESC NULLS LAST LIMIT 1)`, args...)
			if err != nil || updated.RowsAffected() > 0 {
				return err
			}
		} else {
			var exists bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM public.tagvaluelocation WHERE tag_id = $1 AND time = $2)", tag.ID, at).Scan(&exists); err != nil {
				return err
			}
			if exists {
				stored = false
				return nil
			}
		}
		_, err := tx.Exec(ctx, insert, args...)
		return err
	})
	if err != nil {
		return fmt.Errorf("tag %s: storing location: %w", tag.Name, err)
	}
	if stored {
		slog.Info("location stored", "tag", tag.Name, "time", at)
	} else {
		slog.Info("location already stored, skipped", "tag", tag.Name, "time", at)
	}
	return nil
}

// LatestTagValue is the last value in memory of the tag, or nil when the tag never had one
func (manager *TagsManager) LatestTagValue(ctx context.Context, tagID int) (models.TagValue, error) {
	tag, err := manager.Tag(ctx, tagID)
	if err != nil {
		return nil, err
	}
	return tag.GetLatestValue(), nil
}

// NearestTagValueFloat returns the value closest to the time, or ErrNotFound when the tag has none
func (manager *TagsManager) NearestTagValueFloat(ctx context.Context, tagID int, at time.Time) (*models.TagValueFloat, error) {
	var rows []models.TagValueFloat
	err := manager.db.QueryInto(ctx, &rows, "SELECT tag_id AS tagId, time, value FROM tagvaluefloat WHERE tag_id = $1 ORDER BY abs(extract(epoch from (time - $2::timestamptz))) LIMIT 1", tagID, at)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return &rows[0], nil
}

// TagValueFloatHistory returns count values of the tag, newest first
func (manager *TagsManager) TagValueFloatHistory(ctx context.Context, tagID int, count int, offset int) ([]models.TagValueFloat, error) {
	var rows []models.TagValueFloat
	err := manager.db.QueryInto(ctx, &rows, "SELECT tag_id AS tagId, time, value FROM tagvaluefloat WHERE tag_id = $1 ORDER BY time DESC LIMIT $2 OFFSET $3", tagID, count, offset)
	return rows, err
}

// TagValueBooleanHistory is TagValueFloatHistory for a boolean tag
func (manager *TagsManager) TagValueBooleanHistory(ctx context.Context, tagID int, count int, offset int) ([]models.TagValueBoolean, error) {
	var rows []models.TagValueBoolean
	err := manager.db.QueryInto(ctx, &rows, "SELECT tag_id AS tagId, time, value FROM tagvalueboolean WHERE tag_id = $1 ORDER BY time DESC LIMIT $2 OFFSET $3", tagID, count, offset)
	return rows, err
}

// TagValueLocationHistory is TagValueFloatHistory for a location tag
func (manager *TagsManager) TagValueLocationHistory(ctx context.Context, tagID int, count int, offset int) ([]models.TagValueLocation, error) {
	var rows []models.TagValueLocation
	err := manager.db.QueryInto(ctx, &rows, "SELECT id, tag_id AS tagId, latitude, longitude, accuracy, altitude, speed, time FROM tagvaluelocation WHERE tag_id = $1 ORDER BY time DESC LIMIT $2 OFFSET $3", tagID, count, offset)
	return rows, err
}

// MaxRangeRows is the most rows a range answers; it keeps one request from filling the memory
const MaxRangeRows = 100_000

// checkRange is for a query of maxRows + 1 rows: more than maxRows is an error, so a cut range is
// never taken for a whole one
func checkRange(rows int, maxRows int) error {
	if rows > maxRows {
		return fmt.Errorf("%w: the range has more than %d values, ask for a shorter one", ErrInvalid, maxRows)
	}
	return nil
}

// TagValueLocationRange returns the locations between two times, oldest first
func (manager *TagsManager) TagValueLocationRange(ctx context.Context, tagID int, begin time.Time, end time.Time, maxRows int) ([]models.TagValueLocation, error) {
	var rows []models.TagValueLocation
	err := manager.db.QueryInto(ctx, &rows, "SELECT id, tag_id AS tagId, latitude, longitude, accuracy, altitude, speed, time FROM tagvaluelocation WHERE tag_id = $1 AND time BETWEEN $2 AND $3 ORDER BY time ASC LIMIT $4", tagID, begin, end, maxRows+1)
	if err != nil {
		return nil, err
	}
	return rows, checkRange(len(rows), maxRows)
}

// TagValueFloatRange returns the values between two times, oldest first
func (manager *TagsManager) TagValueFloatRange(ctx context.Context, tagID int, begin time.Time, end time.Time, maxRows int) ([]models.TagValueFloat, error) {
	var rows []models.TagValueFloat
	err := manager.db.QueryInto(ctx, &rows, "SELECT tag_id AS tagId, time, value FROM tagvaluefloat WHERE tag_id = $1 AND time BETWEEN $2 AND $3 ORDER BY time ASC LIMIT $4", tagID, begin, end, maxRows+1)
	if err != nil {
		return nil, err
	}
	return rows, checkRange(len(rows), maxRows)
}

// TagValueFloatChanges is TagValueFloatRange without the values that repeat the one before; the last
// value is always there, as it says how recent the range is
func (manager *TagsManager) TagValueFloatChanges(ctx context.Context, tagID int, begin time.Time, end time.Time, maxRows int) ([]models.TagValueFloat, error) {
	query := `SELECT tag_id AS tagId, time, value
		FROM (
			SELECT tag_id, time, value,
				LAG(value) OVER (ORDER BY time) AS previous,
				LEAD(time) OVER (ORDER BY time) AS next_time
			FROM tagvaluefloat
			WHERE tag_id = $1 AND time BETWEEN $2 AND $3
		) readings
		WHERE value IS DISTINCT FROM previous OR next_time IS NULL
		ORDER BY time ASC LIMIT $4`
	var rows []models.TagValueFloat
	if err := manager.db.QueryInto(ctx, &rows, query, tagID, begin, end, maxRows+1); err != nil {
		return nil, err
	}
	return rows, checkRange(len(rows), maxRows)
}

// TagValueFloatTimeSeries returns the average, minimum and maximum of every interval, newest first
func (manager *TagsManager) TagValueFloatTimeSeries(ctx context.Context, tagID int, begin time.Time, end time.Time, intervalMinutes int) ([]models.TagValueFloatTimeSeries, error) {
	query := `SELECT
			time_bucket(make_interval(mins => $4), "time") AS bucket,
			AVG(value) AS avg_value, MAX(value) AS max_value, MIN(value) AS min_value
		FROM public.tagvaluefloat
		WHERE tag_id = $1 AND "time" BETWEEN $2 AND $3
		GROUP BY bucket ORDER BY bucket DESC LIMIT $5`
	var rows []models.TagValueFloatTimeSeries
	if err := manager.db.QueryInto(ctx, &rows, query, tagID, begin, end, intervalMinutes, MaxRangeRows+1); err != nil {
		return nil, err
	}
	return rows, checkRange(len(rows), MaxRangeRows)
}

// PowerConsumption sums the energy counted by a total power tag between two times. A drop of more
// than 0.99 is a counter reset: what the counter shows after it is new energy, except on the NOUS
// A1T, where the sum goes on from there.
func (manager *TagsManager) PowerConsumption(ctx context.Context, tagID int, begin time.Time, end time.Time) (float64, error) {
	query := `SELECT COALESCE(SUM(CASE
				WHEN previous > value + 0.99 THEN CASE WHEN is_nous THEN 0 ELSE value END
				ELSE value - previous
			END), 0)::double precision AS total
		FROM (
			SELECT value, LAG(value) OVER (ORDER BY time) AS previous,
				EXISTS (SELECT 1 FROM public.tag t JOIN public.device d ON d.id = t.device_id WHERE t.id = $1 AND d.type = 'NOUS A1T') AS is_nous
			FROM public.tagvaluefloat
			WHERE tag_id = $1 AND time BETWEEN $2 AND $3
		) readings`
	var rows []struct {
		Total float64 `db:"total"`
	}
	if err := manager.db.QueryInto(ctx, &rows, query, tagID, begin, end); err != nil {
		return 0, err
	}
	return rows[0].Total, nil
}

// PowerConsumptionNearTimestamp returns, for every currentPower tag, its value closest to the
// time within 5 minutes
func (manager *TagsManager) PowerConsumptionNearTimestamp(ctx context.Context, at time.Time) ([]models.PowerConsumptionNearTimestamp, error) {
	powerTags := []*models.Tag{}
	ids := []int{}
	for _, tag := range manager.Tags() {
		if tag.Type == "currentPower" {
			powerTags = append(powerTags, tag)
			ids = append(ids, tag.ID)
		}
	}

	var rows []models.TagValueFloat
	err := manager.db.QueryInto(ctx, &rows, `SELECT DISTINCT ON (tag_id) tag_id AS tagId, time, value
		FROM public.tagvaluefloat
		WHERE tag_id = ANY($1) AND time BETWEEN $2::timestamptz - INTERVAL '5 minutes' AND $2::timestamptz + INTERVAL '5 minutes'
		ORDER BY tag_id, abs(extract(epoch from (time - $2::timestamptz))), time`, ids, at)
	if err != nil {
		return nil, err
	}

	results := []models.PowerConsumptionNearTimestamp{}
	for _, tag := range powerTags {
		for _, row := range rows {
			if row.TagID == tag.ID {
				results = append(results, models.PowerConsumptionNearTimestamp{Tag: tag, Value: row.Value, Time: row.Time})
			}
		}
	}
	return results, nil
}

// DeleteExpiredTagValues deletes the values older than the expires_in days of their tag (tags with
// expires_in = 0 keep everything), a day of values at a time so no statement runs for long
func (manager *TagsManager) DeleteExpiredTagValues(ctx context.Context) error {
	var tags []struct {
		ID        int `db:"id"`
		ExpiresIn int `db:"expires_in"`
	}
	if err := manager.db.QueryInto(ctx, &tags, "SELECT id, expires_in FROM public.tag WHERE expires_in > 0"); err != nil {
		return err
	}
	for _, table := range []string{models.ValueTypeFloat, models.ValueTypeBoolean, models.ValueTypeLocation} {
		total := int64(0)
		for _, tag := range tags {
			cutoff := time.Now().AddDate(0, 0, -tag.ExpiresIn)
			for {
				deleted, err := manager.db.Exec(ctx, "DELETE FROM "+table+" WHERE tag_id = $1 AND time < $2 AND time < (SELECT MIN(time) FROM "+table+" WHERE tag_id = $1) + INTERVAL '1 day'", tag.ID, cutoff)
				if err != nil {
					return fmt.Errorf("deleting expired values of %s: %w", table, err)
				}
				if deleted == 0 {
					break
				}
				total += deleted
			}
		}
		slog.Info("expired tag values deleted", "table", table, "rows", total)
	}
	return nil
}

// totalFloats counts the whole table, which is slow, at most once a minute
func (manager *TagsManager) totalFloats(ctx context.Context) (int, error) {
	manager.countMutex.Lock()
	defer manager.countMutex.Unlock()
	if time.Since(manager.countedAt) < time.Minute {
		return manager.floatCount, nil
	}
	var counts []postgres.CountRow
	if err := manager.db.QueryInto(ctx, &counts, "SELECT COUNT(*) AS total FROM public.tagvaluefloat"); err != nil {
		return 0, err
	}
	manager.floatCount, manager.countedAt = counts[0].Total, time.Now()
	return manager.floatCount, nil
}

// TagValueFloatPage returns a page of tagvaluefloat rows, newest first, with an optional tag filter.
// count is capped to 10000.
func (manager *TagsManager) TagValueFloatPage(ctx context.Context, offset int, count int, tagID *int) (*models.PaginatedResult, error) {
	count = max(1, min(count, 10000))
	offset = max(0, offset)

	where := ""
	filters := []any{}
	total := 0
	if tagID == nil {
		var err error
		if total, err = manager.totalFloats(ctx); err != nil {
			return nil, err
		}
	} else {
		filters = append(filters, *tagID)
		where = "WHERE tag_id = $1"
		var counts []postgres.CountRow
		if err := manager.db.QueryInto(ctx, &counts, "SELECT COUNT(*) AS total FROM public.tagvaluefloat "+where, filters...); err != nil {
			return nil, err
		}
		total = counts[0].Total
	}

	var rows []models.TagValueFloat
	query := fmt.Sprintf("SELECT tag_id AS tagId, time, value FROM public.tagvaluefloat %s ORDER BY time DESC LIMIT $%d OFFSET $%d", where, len(filters)+1, len(filters)+2)
	if err := manager.db.QueryInto(ctx, &rows, query, append(filters, count, offset)...); err != nil {
		return nil, err
	}

	return models.NewPaginatedResult(rows, total, offset, count), nil
}
