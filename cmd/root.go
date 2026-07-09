package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "git sync-fork",
	Short: "Sync your current github fork with upstream and optionally update the local repository.",
	Long:  `Sync your current github fork with upstream and optionally update the local repository.`,
	Run: func(cmd *cobra.Command, args []string) {
		syncFork()

		shouldPull, err := cmd.Flags().GetBool("pull")
		forwardOrExit(err, "Error reading 'pull' flag.")
		if shouldPull {
			hasLocalChanges := runGit("status", "--porcelain")
			if hasLocalChanges != "" {
				forwardOrExit(fmt.Errorf("Please commit your changes or stash them before you pull changes."), "Can not pull changes.")
			}
			pullLocalBranch()
		}
	},
}

func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.Flags().BoolP("pull", "p", false, "pull changes to 'main' branch after syncing fork")
}

func runGit(args ...string) string {
	out, err := exec.Command("git", args...).Output()
	forwardOrExit(err, fmt.Sprintf("git %v: %s", args, err))
	return strings.TrimSpace(string(out))
}

func getMainBranchName() string {
	origin := runGit("remote", "show", "origin")
	branch := parseHeadBranch(origin)
	return branch
}

func parseHeadBranch(origin string) string {
	for _, line := range strings.Split(origin, "\n") {
		if strings.Contains(line, "HEAD branch:") {
			return strings.TrimSpace(strings.Split(line, ":")[1])
		}
	}
	forwardOrExit(fmt.Errorf("Could not determine the 'main' branch name for origin %s", origin), "Could not determine the 'main' branch name")
	return ""
}

func getOwnerAndForkRepoName() string {
	originURL := runGit("remote", "get-url", "origin")
	originURL = strings.TrimSpace(originURL)
	originURL = strings.TrimSuffix(originURL, ".git")
	if ownerAndForkRepoName, ok := strings.CutPrefix(originURL, "https://github.com/"); ok {
		return ownerAndForkRepoName
	}
	forwardOrExit(fmt.Errorf("Could not extract owner nor fork repo name from URL: %s", originURL), "Could not parse owner nor fork repo name")
	return ""
}

func syncFork() {
	mainBranch := getMainBranchName()
	forkRepo := getOwnerAndForkRepoName()
	token := readGithubToken()
	callMergeUpstreamGithubApi(forkRepo, mainBranch, token)
}

func readGithubToken() string {
	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		forwardOrExit(fmt.Errorf("GITHUB_TOKEN is required but current value is ''"), "Missing GITHUB_TOKEN")
	}
	return token
}

func pullLocalBranch() {
	mainBranch := getMainBranchName()
	currentBranch := runGit("branch", "--show-current")
	if currentBranch != mainBranch {
		fmt.Printf("Switching to branch %s to update the local repository\n", mainBranch)
		runGit("checkout", mainBranch)
	}
	runGit("pull", "origin", mainBranch)
	fmt.Printf("Updated local repository\n")
}

func callMergeUpstreamGithubApi(forkRepo, mainBranch, token string) {
	body, err := json.Marshal(map[string]string{"branch": mainBranch})
	forwardOrExit(err, "Error while marshaling payload for merge-upstream endpoint")

	endpoint := fmt.Sprintf("https://api.github.com/repos/%s/merge-upstream", forkRepo)
	req, err := http.NewRequest("POST", endpoint, bytes.NewReader(body))
	forwardOrExit(err, fmt.Sprintf("Error while building POST %s request with payload: %s", endpoint, body))

	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Add("X-GitHub-Api-Version", "2026-03-10")
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	forwardOrExit(err, fmt.Sprintf("Failed to execute POST %s request with payload: %s", endpoint, body))
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		forwardOrExit(fmt.Errorf("GitHub API returned %s", resp.Status), "Merge upstream request executed but unsuccessful")
	}
	fmt.Printf("Synced fork with upstream\n")
}

func forwardOrExit(err error, message string) {
	if err != nil {
		fmt.Printf("Fork sync aborted: %s\n", message)
		fmt.Printf("Error details: %s\n", err)
		os.Exit(1)
	}
}
