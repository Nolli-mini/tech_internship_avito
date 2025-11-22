package main

import (
	"math/rand"
	"time"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) CreateTeam(teamName string, members []User) error {
	team := &Team{TeamName: teamName}
	return s.repo.CreateTeam(team, members)
}

func (s *Service) GetTeam(teamName string) (*Team, []User, error) {
	return s.repo.GetTeam(teamName)
}

func (s *Service) UpdateUserActivity(userID string, isActive bool) (*User, error) {
	return s.repo.UpdateUserActivity(userID, isActive)
}

func (s *Service) CreatePullRequest(prID, prName, authorID string) (*PullRequest, error) {
	author, err := s.repo.GetUser(authorID)
	if err != nil {
		return nil, err
	}

	teamMembers, err := s.repo.GetActiveTeamMembers(author.TeamName, authorID)
	if err != nil {
		return nil, err
	}

	reviewers := s.selectRandomReviewers(teamMembers, 2)

	reviewerIDs := make([]string, 0, len(reviewers))
	for _, reviewer := range reviewers {
		reviewerIDs = append(reviewerIDs, reviewer.UserID)
	}

	now := time.Now()
	pr := &PullRequest{
		PullRequestID:     prID,
		PullRequestName:   prName,
		AuthorID:          authorID,
		Status:            "OPEN",
		AssignedReviewers: StringSlice(reviewerIDs), // Используем StringSlice
		CreatedAt:         &now,
	}

	if err := s.repo.CreatePullRequest(pr); err != nil {
		return nil, err
	}

	return pr, nil
}

func (s *Service) MergePullRequest(prID string) (*PullRequest, error) {
	return s.repo.MergePullRequest(prID)
}

func (s *Service) ReassignReviewer(prID, oldUserID string) (*PullRequest, string, error) {
	pr, err := s.repo.GetPullRequest(prID)
	if err != nil {
		return nil, "", err
	}

	if pr.Status == "MERGED" {
		return nil, "", ErrPRMerged
	}

	if !contains([]string(pr.AssignedReviewers), oldUserID) {
		return nil, "", ErrNotAssigned
	}

	oldUser, err := s.repo.GetUser(oldUserID)
	if err != nil {
		return nil, "", err
	}

	availableMembers, err := s.repo.GetActiveTeamMembers(oldUser.TeamName, oldUserID)
	if err != nil {
		return nil, "", err
	}

	if len(availableMembers) == 0 {
		return nil, "", ErrNoCandidate
	}

	newReviewer := s.selectRandomReviewers(availableMembers, 1)[0]

	newReviewers := make([]string, len(pr.AssignedReviewers))
	copy(newReviewers, []string(pr.AssignedReviewers))

	for i, reviewer := range newReviewers {
		if reviewer == oldUserID {
			newReviewers[i] = newReviewer.UserID
			break
		}
	}

	if err := s.repo.UpdatePullRequestReviewers(prID, newReviewers); err != nil {
		return nil, "", err
	}

	// Обновляем локальный объект
	pr.AssignedReviewers = StringSlice(newReviewers)
	return pr, newReviewer.UserID, nil
}

func (s *Service) GetUserReviewPRs(userID string) ([]PullRequest, error) {
	return s.repo.GetUserReviewPRs(userID)
}

func (s *Service) selectRandomReviewers(users []User, max int) []User {
	if len(users) == 0 {
		return []User{}
	}

	if len(users) <= max {
		return users
	}

	rand.Seed(time.Now().UnixNano())
	rand.Shuffle(len(users), func(i, j int) {
		users[i], users[j] = users[j], users[i]
	})

	return users[:max]
}

func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}
