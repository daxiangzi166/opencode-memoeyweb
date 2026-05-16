package storage

import (
	"database/sql"
	"fmt"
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
	Create(m *Memory) error
	Get(id string) (*Memory, error)
	List(scope string, search string, tags []string, limit, offset int) ([]Memory, int, error)
	Update(m *Memory) error
	Delete(id string) error
	GetAll(scope string) ([]Memory, error)
}

type SQLiteStore struct {
	projectDB *sql.DB
	globalDB  *sql.DB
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
			tags TEXT DEFAULT '',
			scope TEXT DEFAULT 'project' CHECK(scope IN ('project', 'global')),
			project_path TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE INDEX IF NOT EXISTS idx_memories_scope ON memories(scope);
		CREATE INDEX IF NOT EXISTS idx_memories_tags ON memories(tags);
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
	if err := s.projectDB.Close(); err != nil {
		return err
	}
	return s.globalDB.Close()
}

func (s *SQLiteStore) Create(m *Memory) error {
	now := time.Now().UTC()
	m.CreatedAt = now
	m.UpdatedAt = now
	if m.Scope == "" {
		m.Scope = "project"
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

func (s *SQLiteStore) List(scope string, search string, tags []string, limit, offset int) ([]Memory, int, error) {
	var conditions []string
	var args []interface{}

	if scope != "" && scope != "all" {
		conditions = append(conditions, "scope = ?")
		args = append(args, scope)
	}
	if search != "" {
		conditions = append(conditions, "content LIKE ?")
		args = append(args, "%"+search+"%")
	}
	for _, tag := range tags {
		if tag != "" {
			conditions = append(conditions, "tags LIKE ?")
			args = append(args, "%"+tag+"%")
		}
	}

	where := ""
	if len(conditions) > 0 {
		where = "WHERE " + strings.Join(conditions, " AND ")
	}

	var memories []Memory
	var total int

	queryDB := func(db *sql.DB, scopeFilter string) error {
		scopedWhere := where
		if scopeFilter != "" {
			if scopedWhere == "" {
				scopedWhere = "WHERE scope = ?"
			} else {
				scopedWhere += " AND scope = ?"
			}
		}

		countQuery := fmt.Sprintf("SELECT COUNT(*) FROM memories %s", scopedWhere)
		var scopedArgs []interface{}
		scopedArgs = append(scopedArgs, args...)
		if scopeFilter != "" {
			scopedArgs = append(scopedArgs, scopeFilter)
		}
		var count int
		if err := db.QueryRow(countQuery, scopedArgs...).Scan(&count); err != nil {
			return err
		}
		total += count

		if limit > 0 && offset >= 0 {
			dataQuery := fmt.Sprintf("SELECT id, content, tags, scope, project_path, created_at, updated_at FROM memories %s ORDER BY created_at DESC LIMIT ? OFFSET ?", scopedWhere)
			dataArgs := append(scopedArgs, limit, offset)
			rows, err := db.Query(dataQuery, dataArgs...)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var m Memory
				if err := rows.Scan(&m.ID, &m.Content, &m.Tags, &m.Scope, &m.ProjectPath, &m.CreatedAt, &m.UpdatedAt); err != nil {
					return err
				}
				memories = append(memories, m)
			}
		}
		return nil
	}

	if scope == "" || scope == "all" {
		if err := queryDB(s.projectDB, "project"); err != nil {
			return nil, 0, err
		}
		if err := queryDB(s.globalDB, "global"); err != nil {
			return nil, 0, err
		}
	} else {
		if err := queryDB(s.db(scope), ""); err != nil {
			return nil, 0, err
		}
	}

	return memories, total, nil
}

func (s *SQLiteStore) Update(m *Memory) error {
	m.UpdatedAt = time.Now().UTC()
	_, err := s.db(m.Scope).Exec(
		`UPDATE memories SET content = ?, tags = ?, scope = ?, project_path = ?, updated_at = ? WHERE id = ?`,
		m.Content, m.Tags, m.Scope, m.ProjectPath, m.UpdatedAt, m.ID,
	)
	return err
}

func (s *SQLiteStore) Delete(id string) error {
	for _, db := range []*sql.DB{s.projectDB, s.globalDB} {
		if _, err := db.Exec(`DELETE FROM memories WHERE id = ?`, id); err != nil {
			return err
		}
	}
	return nil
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
