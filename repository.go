package main

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"

	"gorm.io/gorm"
)

var (
	ErrTeamExists  = errors.New("team already exists")
	ErrPRExists    = errors.New("PR already exists")
	ErrPRMerged    = errors.New("PR is merged")
	ErrNotAssigned = errors.New("reviewer not assigned")
	ErrNoCandidate = errors.New("no active replacement candidate")
	ErrNotFound    = errors.New("resource not found")
)

// StringSlice тип для работы с JSONB массивом строк в PostgreSQL
type StringSlice []string

// Value преобразует StringSlice в значение для базы данных
func (s StringSlice) Value() (driver.Value, error) {
	if s == nil {
		return "[]", nil
	}
	return json.Marshal(s)
}

// Scan преобразует значение из базы данных в StringSlice
func (s *StringSlice) Scan(value interface{}) error {
	if value == nil {
		*s = StringSlice{}
		return nil
	}

	var bytes []byte
	switch v := value.(type) {
	case []byte:
		bytes = v
	case string:
		bytes = []byte(v)
	default:
		return errors.New("unsupported type for StringSlice")
	}

	return json.Unmarshal(bytes, s)
}

type User struct {
	UserID   string `gorm:"primaryKey;column:user_id"`
	Username string `gorm:"column:username"`
	TeamName string `gorm:"column:team_name"`
	IsActive bool   `gorm:"column:is_active;default:true"`
}

func (User) TableName() string {
	return "users"
}

type Team struct {
	TeamName string `gorm:"primaryKey;column:team_name"`
}

func (Team) TableName() string {
	return "teams"
}

type PullRequest struct {
	PullRequestID     string      `gorm:"primaryKey;column:pull_request_id"`
	PullRequestName   string      `gorm:"column:pull_request_name"`
	AuthorID          string      `gorm:"column:author_id"`
	Status            string      `gorm:"column:status;type:varchar(20);default:'OPEN'"`
	AssignedReviewers StringSlice `gorm:"column:assigned_reviewers;type:jsonb"`
	CreatedAt         *time.Time  `gorm:"column:created_at"`
	MergedAt          *time.Time  `gorm:"column:merged_at"`
}

func (PullRequest) TableName() string {
	return "pull_requests"
}

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) CreateTeam(team *Team, members []User) error {
	var existingTeam Team
	if err := r.db.Where("team_name = ?", team.TeamName).First(&existingTeam).Error; err == nil {
		return ErrTeamExists
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	return r.db.Transaction(func(tx *gorm.DB) error {
		// Создаем команду
		if err := tx.Create(team).Error; err != nil {
			return err
		}

		// Создаем/обновляем пользователей
		for i := range members {
			members[i].TeamName = team.TeamName
			if err := tx.Save(&members[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *Repository) GetTeam(teamName string) (*Team, []User, error) {
	var team Team
	if err := r.db.Where("team_name = ?", teamName).First(&team).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, ErrNotFound
		}
		return nil, nil, err
	}

	// Загружаем пользователей отдельно
	var members []User
	if err := r.db.Where("team_name = ?", teamName).Find(&members).Error; err != nil {
		return nil, nil, err
	}

	return &team, members, nil
}

func (r *Repository) UpdateUserActivity(userID string, isActive bool) (*User, error) {
	var user User
	if err := r.db.Where("user_id = ?", userID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	user.IsActive = isActive
	if err := r.db.Save(&user).Error; err != nil {
		return nil, err
	}

	return &user, nil
}

func (r *Repository) CreatePullRequest(pr *PullRequest) error {
	var existingPR PullRequest
	if err := r.db.Where("pull_request_id = ?", pr.PullRequestID).First(&existingPR).Error; err == nil {
		return ErrPRExists
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	return r.db.Create(pr).Error
}

func (r *Repository) GetPullRequest(prID string) (*PullRequest, error) {
	var pr PullRequest
	if err := r.db.Where("pull_request_id = ?", prID).First(&pr).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &pr, nil
}

func (r *Repository) MergePullRequest(prID string) (*PullRequest, error) {
	var pr PullRequest
	if err := r.db.Where("pull_request_id = ?", prID).First(&pr).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	if pr.Status == "MERGED" {
		return &pr, nil
	}

	now := time.Now()
	pr.Status = "MERGED"
	pr.MergedAt = &now

	if err := r.db.Save(&pr).Error; err != nil {
		return nil, err
	}

	return &pr, nil
}

func (r *Repository) UpdatePullRequestReviewers(prID string, reviewers []string) error {
	return r.db.Model(&PullRequest{}).
		Where("pull_request_id = ?", prID).
		Update("assigned_reviewers", StringSlice(reviewers)).Error
}

func (r *Repository) GetUserReviewPRs(userID string) ([]PullRequest, error) {
	var prs []PullRequest
	// Используем JSONB containment оператор для PostgreSQL
	err := r.db.Where("assigned_reviewers @> ?", `["`+userID+`"]`).Find(&prs).Error
	return prs, err
}

func (r *Repository) GetActiveTeamMembers(teamName string, excludeUserIDs ...string) ([]User, error) {
	var users []User
	query := r.db.Where("team_name = ? AND is_active = ?", teamName, true)

	if len(excludeUserIDs) > 0 {
		query = query.Where("user_id NOT IN ?", excludeUserIDs)
	}

	err := query.Find(&users).Error
	return users, err
}

func (r *Repository) GetUser(userID string) (*User, error) {
	var user User
	if err := r.db.Where("user_id = ?", userID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &user, nil
}

func (r *Repository) UserExists(userID string) (bool, error) {
	var count int64
	err := r.db.Model(&User{}).Where("user_id = ?", userID).Count(&count).Error
	return count > 0, err
}
