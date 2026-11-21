// Package cmd contains all the commands for the Twig CLI
package cmd

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"

	"github.com/spf13/cobra"
	"github.com/trkl-dev/twig/config"
	"github.com/trkl-dev/twig/utils"
)

var rootCmd = &cobra.Command{
	Use:   "twig",
	Short: "Fuzzy-switch to any branch across your repos",
	Long: `Lists every branch across the repos under your project directories,
lets you pick one with fzf, checks it out in a worktree if needed,
and drops you into the directory.`,

	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		config.Cfg = cfg
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		// Start the fzf process, and asynchronously pass in the contents through stdin as
		// the repos/branches are found
		fzfArgs := []string{
			"fzf",
			"--bind", "ctrl-a:reload(go run . --all)",  // Not sure how to hook this into the stdin of the original process
			"--exact",
			"--popup", "center,80%",
			"--prompt=branch > ",
			"--delimiter=\t",
			"--with-nth=1,3", // FIXME: This slows down fzf. I don't think it is necessary
			"--tabstop=24",
			"--header=REPO \tBRANCH (r = remote, wt = worktree)",
		}
		fzf := exec.Command(fzfArgs[0], fzfArgs[1:]...)
		fzf.Stderr = os.Stderr
		stdin, err := fzf.StdinPipe()
		if err != nil {
			panic(err)
		}
		var stdout bytes.Buffer
		fzf.Stdout = &stdout

		err = fzf.Start()
		if err != nil {
			panic(err)
		}

		all, err := cmd.Flags().GetBool("all")
		if err != nil {
			slog.Error("Error reading 'all' flag from Cobra", "err", err)
			return
		}
		var repos []utils.Repo
		if all {
			// This could prob be async?
			repos = utils.FindRepos()
		} else {
			repoPath := ""
			repoName := ""
			repos = []utils.Repo{
				{
					Path: repoPath,
					Name: repoName,
				},
			}
		}

		var wg sync.WaitGroup
		// We know that we will have at _least_ 1 branch per repo found, so may as well pre-allocate for that
		c := make(chan utils.Branch, 100)

		for _, r := range repos {
			wg.Go(func() {
				utils.Branches(r.Path, c)
			})
		}

		// Wait on all the goroutines to complete and close the channel
		go func() {
			wg.Wait()
			close(c)
		}()

		for branch := range c {
			// Binary search for repoName given the repo path
			idx, found := slices.BinarySearchFunc(repos, branch.RepoPath, func(r utils.Repo, t string) int {
				return cmp.Compare(r.Path, t)
			})
			if !found {
				panic("impossible")
			}
			repo := repos[idx]

			_, err = stdin.Write(fmt.Appendf(nil, "%s\t%s\t%s\t%s\n", repo.Name, branch.Name, branch.Display(), repo.Path))
			if err != nil {
				panic(err)
			}
		}

		err = stdin.Close()
		if err != nil {
			panic(err)
		}

		err = fzf.Wait()
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			if exitErr.ExitCode() == 130 {
				slog.Debug("User exited fzf without making selection")
			} else {
				slog.Error("Error during fzf command", "err", exitErr)
			}
			return
		}

		slog.Debug("branch chosen", "selection", stdout.String())
		selected := strings.TrimSpace(stdout.String())
		parts := strings.SplitN(selected, "\t", 4)
		if len(parts) < 4 {
			os.Exit(0)
		}
		repoName, fullBranch, repoPath := parts[0], parts[1], parts[3]
		_ = strings.TrimPrefix(fullBranch, "origin/")

		wtPath, err := utils.EnsureWorktree(repoPath, repoName, fullBranch)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		// print to stdout which is used to change directory
		fmt.Println(wtPath)
	},
}

func init() {
	rootCmd.Flags().BoolP("all", "a", false, "Search all repos.")
}

// Execute runs the root command. Called by main.
func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}
