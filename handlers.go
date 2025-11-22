package main

import (
	"net/http"
	"time"

	"pr-reviewer-service/internal/api"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// GetHealth implements api.ServerInterface.
func (h *Handler) GetHealth(c *gin.Context) {
	version := "1.0.0" // Создаем переменную
	health := api.HealthResponse{
		Status:    "UP",
		Timestamp: time.Now(),
		Version:   &version, // Передаем указатель
	}
	c.JSON(http.StatusOK, health)
}

// PostPullRequestCreate implements api.ServerInterface.
func (h *Handler) PostPullRequestCreate(c *gin.Context) {
	var req api.PostPullRequestCreateJSONBody
	if err := c.BindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, createErrorResponse("INVALID_INPUT", err.Error()))
		return
	}

	pr, err := h.service.CreatePullRequest(req.PullRequestId, req.PullRequestName, req.AuthorId)
	if err != nil {
		switch err {
		case ErrNotFound:
			c.JSON(http.StatusNotFound, createErrorResponse("NOT_FOUND", err.Error()))
		case ErrPRExists:
			c.JSON(http.StatusConflict, createErrorResponse("PR_EXISTS", err.Error()))
		default:
			c.JSON(http.StatusInternalServerError, createErrorResponse("INTERNAL_ERROR", err.Error()))
		}
		return
	}

	responsePR := convertPRToAPI(pr)
	c.JSON(http.StatusCreated, gin.H{"pr": responsePR})
}

// PostPullRequestMerge implements api.ServerInterface.
func (h *Handler) PostPullRequestMerge(c *gin.Context) {
	var req api.PostPullRequestMergeJSONBody
	if err := c.BindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, createErrorResponse("INVALID_INPUT", err.Error()))
		return
	}

	pr, err := h.service.MergePullRequest(req.PullRequestId)
	if err != nil {
		if err == ErrNotFound {
			c.JSON(http.StatusNotFound, createErrorResponse("NOT_FOUND", err.Error()))
		} else {
			c.JSON(http.StatusInternalServerError, createErrorResponse("INTERNAL_ERROR", err.Error()))
		}
		return
	}

	responsePR := convertPRToAPI(pr)
	c.JSON(http.StatusOK, gin.H{"pr": responsePR})
}

// PostPullRequestReassign implements api.ServerInterface.
func (h *Handler) PostPullRequestReassign(c *gin.Context) {
	var req api.PostPullRequestReassignJSONBody
	if err := c.BindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, createErrorResponse("INVALID_INPUT", err.Error()))
		return
	}

	pr, newUserID, err := h.service.ReassignReviewer(req.PullRequestId, req.OldUserId)
	if err != nil {
		switch err {
		case ErrNotFound:
			c.JSON(http.StatusNotFound, createErrorResponse("NOT_FOUND", err.Error()))
		case ErrPRMerged:
			c.JSON(http.StatusConflict, createErrorResponse("PR_MERGED", err.Error()))
		case ErrNotAssigned:
			c.JSON(http.StatusConflict, createErrorResponse("NOT_ASSIGNED", err.Error()))
		case ErrNoCandidate:
			c.JSON(http.StatusConflict, createErrorResponse("NO_CANDIDATE", err.Error()))
		default:
			c.JSON(http.StatusInternalServerError, createErrorResponse("INTERNAL_ERROR", err.Error()))
		}
		return
	}

	responsePR := convertPRToAPI(pr)
	c.JSON(http.StatusOK, gin.H{
		"pr":          responsePR,
		"replaced_by": newUserID,
	})
}

// PostTeamAdd implements api.ServerInterface.
func (h *Handler) PostTeamAdd(c *gin.Context) {
	var team api.Team
	if err := c.BindJSON(&team); err != nil {
		c.JSON(http.StatusBadRequest, createErrorResponse("INVALID_INPUT", err.Error()))
		return
	}

	members := make([]User, len(team.Members))
	for i, member := range team.Members {
		members[i] = User{
			UserID:   member.UserId,
			Username: member.Username,
			IsActive: member.IsActive,
		}
	}

	if err := h.service.CreateTeam(team.TeamName, members); err != nil {
		switch err {
		case ErrTeamExists:
			c.JSON(http.StatusBadRequest, createErrorResponse("TEAM_EXISTS", err.Error()))
		default:
			c.JSON(http.StatusInternalServerError, createErrorResponse("INTERNAL_ERROR", err.Error()))
		}
		return
	}

	// Получаем созданную команду для ответа
	createdTeam, teamMembers, err := h.service.GetTeam(team.TeamName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, createErrorResponse("INTERNAL_ERROR", err.Error()))
		return
	}

	responseTeam := convertTeamToAPI(createdTeam, teamMembers)
	c.JSON(http.StatusCreated, gin.H{"team": responseTeam})
}

// GetTeamGet implements api.ServerInterface.
func (h *Handler) GetTeamGet(c *gin.Context, params api.GetTeamGetParams) {
	team, members, err := h.service.GetTeam(params.TeamName)
	if err != nil {
		if err == ErrNotFound {
			c.JSON(http.StatusNotFound, createErrorResponse("NOT_FOUND", err.Error()))
		} else {
			c.JSON(http.StatusInternalServerError, createErrorResponse("INTERNAL_ERROR", err.Error()))
		}
		return
	}

	responseTeam := convertTeamToAPI(team, members)
	c.JSON(http.StatusOK, responseTeam)
}

// GetUsersGetReview implements api.ServerInterface.
func (h *Handler) GetUsersGetReview(c *gin.Context, params api.GetUsersGetReviewParams) {
	prs, err := h.service.GetUserReviewPRs(params.UserId)
	if err != nil {
		c.JSON(http.StatusInternalServerError, createErrorResponse("INTERNAL_ERROR", err.Error()))
		return
	}

	responsePRs := make([]api.PullRequestShort, len(prs))
	for i, pr := range prs {
		responsePRs[i] = api.PullRequestShort{
			PullRequestId:   pr.PullRequestID,
			PullRequestName: pr.PullRequestName,
			AuthorId:        pr.AuthorID,
			Status:          api.PullRequestShortStatus(pr.Status),
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"user_id":       params.UserId,
		"pull_requests": responsePRs,
	})
}

// PostUsersSetIsActive implements api.ServerInterface.
func (h *Handler) PostUsersSetIsActive(c *gin.Context) {
	var req struct {
		UserID   string `json:"user_id"`
		IsActive bool   `json:"is_active"`
	}

	if err := c.BindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, createErrorResponse("INVALID_INPUT", err.Error()))
		return
	}

	user, err := h.service.UpdateUserActivity(req.UserID, req.IsActive)
	if err != nil {
		if err == ErrNotFound {
			c.JSON(http.StatusNotFound, createErrorResponse("NOT_FOUND", err.Error()))
		} else {
			c.JSON(http.StatusInternalServerError, createErrorResponse("INTERNAL_ERROR", err.Error()))
		}
		return
	}

	responseUser := api.User{
		UserId:   user.UserID,
		Username: user.Username,
		TeamName: user.TeamName,
		IsActive: user.IsActive,
	}
	c.JSON(http.StatusOK, gin.H{"user": responseUser})
}

func createErrorResponse(code, message string) api.ErrorResponse {
	return api.ErrorResponse{
		Error: struct {
			Code    api.ErrorResponseErrorCode `json:"code"`
			Message string                     `json:"message"`
		}{
			Code:    api.ErrorResponseErrorCode(code),
			Message: message,
		},
	}
}

func convertTeamToAPI(team *Team, members []User) api.Team {
	apiMembers := make([]api.TeamMember, len(members))
	for i, member := range members {
		apiMembers[i] = api.TeamMember{
			UserId:   member.UserID,
			Username: member.Username,
			IsActive: member.IsActive,
		}
	}
	return api.Team{
		TeamName: team.TeamName,
		Members:  apiMembers,
	}
}

func convertPRToAPI(pr *PullRequest) api.PullRequest {
	return api.PullRequest{
		PullRequestId:     pr.PullRequestID,
		PullRequestName:   pr.PullRequestName,
		AuthorId:          pr.AuthorID,
		Status:            api.PullRequestStatus(pr.Status),
		AssignedReviewers: pr.AssignedReviewers,
		CreatedAt:         pr.CreatedAt,
		MergedAt:          pr.MergedAt,
	}
}
