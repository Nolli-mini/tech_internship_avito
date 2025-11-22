package integration

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	"pr-reviewer-service/internal/api"
)

type IntegrationTestSuite struct {
	suite.Suite
	client *api.ClientWithResponses
	ctx    context.Context
}

func TestIntegrationSuite(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}
	suite.Run(t, new(IntegrationTestSuite))
}

func (s *IntegrationTestSuite) SetupSuite() {
	baseURL := os.Getenv("API_BASE_URL")
	if baseURL == "" {
		baseURL = "http://localhost:8080"
	}

	client, err := api.NewClientWithResponses(baseURL)
	s.Require().NoError(err)
	s.client = client
	s.ctx = context.Background()

	// Wait for service to be healthy
	s.Require().NoError(s.waitForHealthy(), "Service should be healthy")
}

func (s *IntegrationTestSuite) waitForHealthy() error {
	for i := 0; i < 3; i++ {
		// Try to make a simple request to check if service is up
		_, err := s.client.GetHealthWithResponse(s.ctx)
		if err == nil {
			return nil
		}
		fmt.Println(err.Error())
		time.Sleep(2 * time.Second)
	}
	return assert.AnError
}

func (s *IntegrationTestSuite) Test01_TeamLifecycle() {
	teamName := "test-team-" + time.Now().Format("150405")
	team := api.Team{
		TeamName: teamName,
		Members: []api.TeamMember{
			{
				UserId:   "user1",
				Username: "Test User 1",
				IsActive: true,
			},
			{
				UserId:   "user2",
				Username: "Test User 2",
				IsActive: true,
			},
			{
				UserId:   "user3",
				Username: "Test User 3",
				IsActive: true,
			},
		},
	}

	// Create team
	resp, err := s.client.PostTeamAddWithResponse(s.ctx, team)
	s.Require().NoError(err)
	s.Require().Equal(201, resp.StatusCode())
	s.Require().NotNil(resp.JSON201)
	s.Require().NotNil(resp.JSON201.Team)
	s.Assert().Equal(teamName, resp.JSON201.Team.TeamName)
	s.Assert().Len(resp.JSON201.Team.Members, 3)

	// Try to create duplicate team
	dupResp, err := s.client.PostTeamAddWithResponse(s.ctx, team)
	s.Require().NoError(err)
	s.Require().Equal(400, dupResp.StatusCode())
	s.Require().NotNil(dupResp.JSON400)
	s.Assert().Equal("TEAM_EXISTS", string(dupResp.JSON400.Error.Code))

	// Get team
	getResp, err := s.client.GetTeamGetWithResponse(s.ctx, &api.GetTeamGetParams{
		TeamName: teamName,
	})
	s.Require().NoError(err)
	s.Require().Equal(200, getResp.StatusCode())
	s.Require().NotNil(getResp.JSON200)
	s.Assert().Equal(teamName, getResp.JSON200.TeamName)
	s.Assert().Len(getResp.JSON200.Members, 3)
}

func (s *IntegrationTestSuite) Test02_PRLifecycle() {
	teamName := "pr-team-" + time.Now().Format("150405")

	// First create a team
	team := api.Team{
		TeamName: teamName,
		Members: []api.TeamMember{
			{
				UserId:   "author1",
				Username: "Author User",
				IsActive: true,
			},
			{
				UserId:   "reviewer1",
				Username: "Reviewer 1",
				IsActive: true,
			},
			{
				UserId:   "reviewer2",
				Username: "Reviewer 2",
				IsActive: true,
			},
		},
	}

	_, err := s.client.PostTeamAddWithResponse(s.ctx, team)
	s.Require().NoError(err)

	// Create PR
	prID := "pr-test-" + time.Now().Format("150405")
	prCreate := api.PostPullRequestCreateJSONRequestBody{
		PullRequestId:   prID,
		PullRequestName: "Test PR",
		AuthorId:        "author1",
	}

	createResp, err := s.client.PostPullRequestCreateWithResponse(s.ctx, prCreate)
	s.Require().NoError(err)
	s.Require().Equal(201, createResp.StatusCode())
	s.Require().NotNil(createResp.JSON201)
	s.Require().NotNil(createResp.JSON201.Pr)
	s.Assert().Equal(prID, createResp.JSON201.Pr.PullRequestId)
	s.Assert().Equal("OPEN", string(createResp.JSON201.Pr.Status))
	s.Assert().Len(createResp.JSON201.Pr.AssignedReviewers, 2)

	// Try to create duplicate PR
	dupResp, err := s.client.PostPullRequestCreateWithResponse(s.ctx, prCreate)
	s.Require().NoError(err)
	s.Require().Equal(409, dupResp.StatusCode())
	s.Require().NotNil(dupResp.JSON409)
	s.Assert().Equal("PR_EXISTS", string(dupResp.JSON409.Error.Code))

	// Merge PR
	mergeResp, err := s.client.PostPullRequestMergeWithResponse(s.ctx, api.PostPullRequestMergeJSONRequestBody{
		PullRequestId: prID,
	})
	s.Require().NoError(err)
	s.Require().Equal(200, mergeResp.StatusCode())
	s.Require().NotNil(mergeResp.JSON200)
	s.Require().NotNil(mergeResp.JSON200.Pr)
	s.Assert().Equal("MERGED", string(mergeResp.JSON200.Pr.Status))

	// Try to merge again (idempotent)
	mergeResp2, err := s.client.PostPullRequestMergeWithResponse(s.ctx, api.PostPullRequestMergeJSONRequestBody{
		PullRequestId: prID,
	})
	s.Require().NoError(err)
	s.Require().Equal(200, mergeResp2.StatusCode())
}

func (s *IntegrationTestSuite) Test03_UserManagement() {
	teamName := "user-mgmt-team-" + time.Now().Format("150405")

	team := api.Team{
		TeamName: teamName,
		Members: []api.TeamMember{
			{
				UserId:   "active-user",
				Username: "Active User",
				IsActive: true,
			},
		},
	}

	_, err := s.client.PostTeamAddWithResponse(s.ctx, team)
	s.Require().NoError(err)

	// Deactivate user
	deactivateResp, err := s.client.PostUsersSetIsActiveWithResponse(s.ctx, api.PostUsersSetIsActiveJSONRequestBody{
		UserId:   "active-user",
		IsActive: false,
	})
	s.Require().NoError(err)
	s.Require().Equal(200, deactivateResp.StatusCode())
	s.Require().NotNil(deactivateResp.JSON200)
	s.Require().NotNil(deactivateResp.JSON200.User)
	s.Assert().False(deactivateResp.JSON200.User.IsActive)

	// Reactivate user
	reactivateResp, err := s.client.PostUsersSetIsActiveWithResponse(s.ctx, api.PostUsersSetIsActiveJSONRequestBody{
		UserId:   "active-user",
		IsActive: true,
	})
	s.Require().NoError(err)
	s.Require().Equal(200, reactivateResp.StatusCode())
	s.Require().NotNil(reactivateResp.JSON200)
	s.Require().NotNil(reactivateResp.JSON200.User)
	s.Assert().True(reactivateResp.JSON200.User.IsActive)
}

func (s *IntegrationTestSuite) Test04_ReviewAssignment() {
	teamName := "review-team-" + time.Now().Format("150405")

	team := api.Team{
		TeamName: teamName,
		Members: []api.TeamMember{
			{
				UserId:   "pr-author",
				Username: "PR Author",
				IsActive: true,
			},
			{
				UserId:   "reviewer-a",
				Username: "Reviewer A",
				IsActive: true,
			},
			{
				UserId:   "reviewer-b",
				Username: "Reviewer B",
				IsActive: true,
			},
			{
				UserId:   "reviewer-c",
				Username: "Reviewer C",
				IsActive: true,
			},
		},
	}

	_, err := s.client.PostTeamAddWithResponse(s.ctx, team)
	s.Require().NoError(err)

	// Create PR
	prID := "review-pr-" + time.Now().Format("150405")
	prCreate := api.PostPullRequestCreateJSONRequestBody{
		PullRequestId:   prID,
		PullRequestName: "Review Test PR",
		AuthorId:        "pr-author",
	}

	createResp, err := s.client.PostPullRequestCreateWithResponse(s.ctx, prCreate)
	s.Require().NoError(err)
	s.Require().Equal(201, createResp.StatusCode())
	s.Require().NotNil(createResp.JSON201.Pr)
	s.Assert().Len(createResp.JSON201.Pr.AssignedReviewers, 2)

	// Check user reviews for one of the assigned reviewers
	reviewer := createResp.JSON201.Pr.AssignedReviewers[0]
	reviewsResp, err := s.client.GetUsersGetReviewWithResponse(s.ctx, &api.GetUsersGetReviewParams{
		UserId: reviewer,
	})
	s.Require().NoError(err)
	s.Require().Equal(200, reviewsResp.StatusCode())
	s.Require().NotNil(reviewsResp.JSON200)
	s.Assert().Equal(reviewer, reviewsResp.JSON200.UserId)

	// Should contain our PR
	found := false
	for _, pr := range reviewsResp.JSON200.PullRequests {
		if pr.PullRequestId == prID {
			found = true
			break
		}
	}
	s.Assert().True(found, "User should be assigned to the PR")
}

func (s *IntegrationTestSuite) Test05_ErrorScenarios() {
	// Try to get non-existent team
	getResp, err := s.client.GetTeamGetWithResponse(s.ctx, &api.GetTeamGetParams{
		TeamName: "non-existent-team-12345",
	})
	s.Require().NoError(err)
	s.Require().Equal(404, getResp.StatusCode())
	s.Require().NotNil(getResp.JSON404)
	s.Assert().Equal("NOT_FOUND", string(getResp.JSON404.Error.Code))

	// Try to create PR for non-existent user
	prCreate := api.PostPullRequestCreateJSONRequestBody{
		PullRequestId:   "pr-nonexistent-user",
		PullRequestName: "Test PR",
		AuthorId:        "non-existent-user-12345",
	}

	createResp, err := s.client.PostPullRequestCreateWithResponse(s.ctx, prCreate)
	s.Require().NoError(err)
	s.Require().Equal(404, createResp.StatusCode())
	s.Require().NotNil(createResp.JSON404)

	// Try to merge non-existent PR
	mergeResp, err := s.client.PostPullRequestMergeWithResponse(s.ctx, api.PostPullRequestMergeJSONRequestBody{
		PullRequestId: "non-existent-pr-12345",
	})
	s.Require().NoError(err)
	s.Require().Equal(404, mergeResp.StatusCode())
	s.Require().NotNil(mergeResp.JSON404)
}

func (s *IntegrationTestSuite) Test06_PRReassignment() {
	teamName := "reassign-team-" + time.Now().Format("150405")

	team := api.Team{
		TeamName: teamName,
		Members: []api.TeamMember{
			{
				UserId:   "rauthor",
				Username: "Reassign Author",
				IsActive: true,
			},
			{
				UserId:   "rold",
				Username: "Old Reviewer",
				IsActive: true,
			},
			{
				UserId:   "rnew",
				Username: "New Reviewer",
				IsActive: true,
			},
		},
	}

	_, err := s.client.PostTeamAddWithResponse(s.ctx, team)
	s.Require().NoError(err)

	// Create PR
	prID := "reassign-pr-" + time.Now().Format("150405")
	prCreate := api.PostPullRequestCreateJSONRequestBody{
		PullRequestId:   prID,
		PullRequestName: "Reassign Test PR",
		AuthorId:        "rauthor",
	}

	createResp, err := s.client.PostPullRequestCreateWithResponse(s.ctx, prCreate)
	s.Require().NoError(err)
	s.Require().Equal(201, createResp.StatusCode())
	s.Require().NotNil(createResp.JSON201.Pr)

	// Try to reassign (need to know which reviewer was assigned)
	if len(createResp.JSON201.Pr.AssignedReviewers) > 0 {
		oldReviewer := createResp.JSON201.Pr.AssignedReviewers[0]

		reassignResp, err := s.client.PostPullRequestReassignWithResponse(s.ctx, api.PostPullRequestReassignJSONRequestBody{
			PullRequestId: prID,
			OldUserId:     oldReviewer,
		})

		fmt.Printf("err: %v\n", err)

		// This might succeed or fail depending on available candidates
		if reassignResp != nil && reassignResp.StatusCode() == 200 {
			s.Require().NotNil(reassignResp.JSON200)
			s.Assert().NotEmpty(reassignResp.JSON200.ReplacedBy)
		} else if reassignResp != nil && reassignResp.StatusCode() == 409 {
			s.Require().NotNil(reassignResp.JSON409)
			// This is acceptable if no candidates available
		}
	}
}
