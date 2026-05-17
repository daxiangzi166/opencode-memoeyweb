package storage

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Memory struct {
	ID          string    `json:"id"`
	Content     string    `json:"content"`
	Tags        string    `json:"tags"`
	Scope       string    `json:"scope"`
	ProjectPath string    `json:"project_path"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Store interface {
	Init() error
	Close() error
	Ping() (projectOK, globalOK bool)
	Create(m *Memory) error
	Get(id string) (*Memory, error)
	List(scope string, search string, tags []string, limit, offset int) ([]Memory, int, error)
	Update(m *Memory) error
	Delete(id string) error
	GetAll(scope string) ([]Memory, error)
}

type SQLiteStore struct {
	projectDB   *sql.DB
	globalDB    *sql.DB
	projectPath string
	globalPath  string
}

func NewSQLiteStore(projectPath, globalPath string) *SQLiteStore {
	return &SQLiteStore{
		projectPath: projectPath,
		globalPath:  globalPath,
	}
}

func (s *SQLiteStore) Init() error {
	var err error
	s.projectDB, err = sql.Open("sqlite3", s.projectPath+"?_journal_mode=WAL&_busy_timeout=5000")
	if err != nil {
		return fmt.Errorf("open project db: %w", err)
	}
	s.globalDB, err = sql.Open("sqlite3", s.globalPath+"?_journal_mode=WAL&_busy_timeout=5000")
	if err != nil {
		return fmt.Errorf("open global db: %w", err)
	}
	for _, db := range []*sql.DB{s.projectDB, s.globalDB} {
		if err := s.createSchema(db); err != nil {
			return err
		}
	}
	return nil
}

func (s *SQLiteStore) createSchema(db *sql.DB) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS memories (
			id TEXT PRIMARY KEY,
			content TEXT NOT NULL,
			tags TEXT DEFAULT '[]',
			scope TEXT DEFAULT 'project' CHECK(scope IN ('project', 'global')),
			project_path TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE INDEX IF NOT EXISTS idx_memories_scope ON memories(scope);
		CREATE INDEX IF NOT EXISTS idx_memories_created ON memories(created_at);
	`)
	return err
}

func (s *SQLiteStore) db(scope string) *sql.DB {
	if scope == "global" {
		return s.globalDB
	}
	return s.projectDB
}

func (s *SQLiteStore) Close() error {
	var errs []string
	if s.projectDB != nil {
		if err := s.projectDB.Close(); err != nil {
			errs = append(errs, fmt.Sprintf("project db: %v", err))
		}
	}
	if s.globalDB != nil {
		if err := s.globalDB.Close(); err != nil {
			errs = append(errs, fmt.Sprintf("global db: %v", err))
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("close errors: %s", strings.Join(errs, "; "))
	}
	return nil
}

func (s *SQLiteStore) Ping() (projectOK, globalOK bool) {
	if s.projectDB != nil && s.projectDB.Ping() == nil {
		projectOK = true
	}
	if s.globalDB != nil && s.globalDB.Ping() == nil {
		globalOK = true
	}
	return
}

func ParseTags(s string) []string {
	var tags []string
	if err := json.Unmarshal([]byte(s), &tags); err == nil {
		result := make([]string, 0, len(tags))
		for _, t := range tags {
			if trimmed := strings.TrimSpace(t); trimmed != "" {
				result = append(result, trimmed)
			}
		}
		return result
	}
	parts := strings.Split(s, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func MigrateTags(db *sql.DB) (int, error) {
	rows, err := db.Query(`SELECT id, tags FROM memories WHERE tags NOT LIKE '[%'`)
	if err != nil {
		return 0, fmt.Errorf("query legacy tags: %w", err)
	}
	defer rows.Close()

	type toMigrate struct {
		id   string
		tags string
	}
	var items []toMigrate
	for rows.Next() {
		var item toMigrate
		if err := rows.Scan(&item.id, &item.tags); err != nil {
			continue
		}
		items = append(items, item)
	}
	rows.Close()

	count := 0
	for _, item := range items {
		tagList := ParseTags(item.tags)
		b, err := json.Marshal(tagList)
		if err != nil {
			log.Printf("[migrate] skip id=%s: marshal error=%v", item.id, err)
			continue
		}
		if _, err := db.Exec(`UPDATE memories SET tags = ? WHERE id = ?`, string(b), item.id); err != nil {
			log.Printf("[migrate] failed id=%s: %v", item.id, err)
			continue
		}
		count++
	}
	return count, nil
}

func MigrateAll(s *SQLiteStore) (projectCount, globalCount int, err error) {
	if count, err := MigrateTags(s.projectDB); err != nil {
		return 0, 0, fmt.Errorf("project db: %w", err)
	} else {
		projectCount = count
	}
	if count, err := MigrateTags(s.globalDB); err != nil {
		return projectCount, 0, fmt.Errorf("global db: %w", err)
	} else {
		globalCount = count
	}
	return
}

func (s *SQLiteStore) Create(m *Memory) error {
	now := time.Now().UTC()
	m.CreatedAt = now
	m.UpdatedAt = now
	if m.Scope == "" {
		m.Scope = "project"
	}
	if !json.Valid([]byte(m.Tags)) {
		tags := ParseTags(m.Tags)
		b, _ := json.Marshal(tags)
		m.Tags = string(b)
	}
	_, err := s.db(m.Scope).Exec(
		`INSERT INTO memories (id, content, tags, scope, project_path, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.Content, m.Tags, m.Scope, m.ProjectPath, m.CreatedAt, m.UpdatedAt,
	)
	return err
}

func (s *SQLiteStore) Get(id string) (*Memory, error) {
	var m Memory
	err := s.projectDB.QueryRow(
		`SELECT id, content, tags, scope, project_path, created_at, updated_at FROM memories WHERE id = ?`, id,
	).Scan(&m.ID, &m.Content, &m.Tags, &m.Scope, &m.ProjectPath, &m.CreatedAt, &m.UpdatedAt)
	if err == sql.ErrNoRows {
		err = s.globalDB.QueryRow(
			`SELECT id, content, tags, scope, project_path, created_at, updated_at FROM memories WHERE id = ?`, id,
		).Scan(&m.ID, &m.Content, &m.Tags, &m.Scope, &m.ProjectPath, &m.CreatedAt, &m.UpdatedAt)
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *SQLiteStore) buildWhere(search string, tags []string, scopeFilter string) (string, []interface{}) {
	var conditions []string
	var args []interface{}

	if scopeFilter != "" {
		conditions = append(conditions, "scope = ?")
		args = append(args, scopeFilter)
	}
	if search != "" {
		conditions = append(conditions, "content LIKE ?")
		args = append(args, "%"+search+"%")
	}
	for _, tag := range tags {
		if tag != "" {
			conditions = append(conditions, `EXISTS (SELECT 1 FROM json_each(memories.tags) WHERE json_each.value = ?)`)
			args = append(args, tag)
		}
	}

	where := ""
	if len(conditions) > 0 {
		where = "WHERE " + strings.Join(conditions, " AND ")
	}
	return where, args
}

func (s *SQLiteStore) List(scope string, search string, tags []string, limit, offset int) ([]Memory, int, error) {
	if scope == "" || scope == "all" {
		return s.listAll(search, tags, limit, offset)
	}
	return s.listSingle(scope, search, tags, limit, offset)
}

func (s *SQLiteStore) listSingle(scope string, search string, tags []string, limit, offset int) ([]Memory, int, error) {
	where, args := s.buildWhere(search, tags, scope)

	var total int
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM memories %s", where)
	if err := s.db(scope).QueryRow(countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	dataQuery := fmt.Sprintf("SELECT id, content, tags, scope, project_path, created_at, updated_at FROM memories %s ORDER BY created_at DESC LIMIT ? OFFSET ?", where)
	dataArgs := append(args, limit, offset)
	rows, err := s.db(scope).Query(dataQuery, dataArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var memories []Memory
	for rows.Next() {
		var m Memory
		if err := rows.Scan(&m.ID, &m.Content, &m.Tags, &m.Scope, &m.ProjectPath, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, 0, err
		}
		memories = append(memories, m)
	}
	return memories, total, nil
}

func (s *SQLiteStore) listAll(search string, tags []string, limit, offset int) ([]Memory, int, error) {
	where, args := s.buildWhere(search, tags, "")

	var total int
	for _, db := range []*sql.DB{s.projectDB, s.globalDB} {
		countQuery := fmt.Sprintf("SELECT COUNT(*) FROM memories %s", where)
		var count int
		if err := db.QueryRow(countQuery, args...).Scan(&count); err != nil {
			return nil, 0, err
		}
		total += count
	}

	fetchSize := limit + offset
	memories := make([]Memory, 0, fetchSize*2)

	for _, db := range []*sql.DB{s.projectDB, s.globalDB} {
		dataQuery := fmt.Sprintf(
			"SELECT id, content, tags, scope, project_path, created_at, updated_at FROM memories %s ORDER BY created_at DESC LIMIT ?",
			where,
		)
		dataArgs := append(args, fetchSize)
		rows, err := db.Query(dataQuery, dataArgs...)
		if err != nil {
			return nil, 0, err
		}

		for rows.Next() {
			var m Memory
			if err := rows.Scan(&m.ID, &m.Content, &m.Tags, &m.Scope, &m.ProjectPath, &m.CreatedAt, &m.UpdatedAt); err != nil {
				rows.Close()
				return nil, 0, err
			}
			memories = append(memories, m)
		}
		rows.Close()
	}

	sort.Slice(memories, func(i, j int) bool {
		return memories[i].CreatedAt.After(memories[j].CreatedAt)
	})

	start := offset
	if start > len(memories) {
		start = len(memories)
	}
	end := start + limit
	if end > len(memories) {
		end = len(memories)
	}

	return memories[start:end], total, nil
}

func (s *SQLiteStore) Update(m *Memory) error {
	existing, err := s.Get(m.ID)
	if err != nil {
		return err
	}

	m.UpdatedAt = time.Now().UTC()
	if !json.Valid([]byte(m.Tags)) {
		tags := ParseTags(m.Tags)
		b, _ := json.Marshal(tags)
		m.Tags = string(b)
	}

	if existing.Scope != m.Scope {
		if _, err := s.db(m.Scope).Exec(
			`INSERT INTO memories (id, content, tags, scope, project_path, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			m.ID, m.Content, m.Tags, m.Scope, m.ProjectPath, existing.CreatedAt, m.UpdatedAt,
		); err != nil {
			return fmt.Errorf("insert into new scope %s: %w", m.Scope, err)
		}

		if _, err := s.db(existing.Scope).Exec(`DELETE FROM memories WHERE id = ?`, m.ID); err != nil {
			s.db(m.Scope).Exec(`DELETE FROM memories WHERE id = ?`, m.ID)
			return fmt.Errorf("delete from old scope %s (rolled back insert): %w", existing.Scope, err)
		}
		return nil
	}

	_, err = s.db(m.Scope).Exec(
		`UPDATE memories SET content = ?, tags = ?, scope = ?, project_path = ?, updated_at = ? WHERE id = ?`,
		m.Content, m.Tags, m.Scope, m.ProjectPath, m.UpdatedAt, m.ID,
	)
	return err
}

func (s *SQLiteStore) Delete(id string) error {
	m, err := s.Get(id)
	if err != nil {
		return err
	}
	_, err = s.db(m.Scope).Exec(`DELETE FROM memories WHERE id = ?`, id)
	return err
}

func (s *SQLiteStore) GetAll(scope string) ([]Memory, error) {
	db := s.projectDB
	scopeFilter := "project"
	if scope == "global" {
		db = s.globalDB
		scopeFilter = "global"
	}
	rows, err := db.Query(
		`SELECT id, content, tags, scope, project_path, created_at, updated_at FROM memories WHERE scope = ? ORDER BY created_at DESC`,
		scopeFilter,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var memories []Memory
	for rows.Next() {
		var m Memory
		if err := rows.Scan(&m.ID, &m.Content, &m.Tags, &m.Scope, &m.ProjectPath, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, err
		}
		memories = append(memories, m)
	}
	return memories, nil
}
