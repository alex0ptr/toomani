package cmd

import (
	"fmt"

	"github.com/alex0ptr/toomani/business"
	"github.com/alex0ptr/toomani/pkg"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func NewGithubCmd() *cobra.Command {
	var (
		host  string
		token string
		owner string
	)

	cmd := &cobra.Command{
		Use:   "github",
		Short: "Use GitHub for mani file generation.",
		Long: `The github command uses github.com or a GitHub Enterprise Server instance to generate a mani file.
It crawls repositories from a provided organization or user and creates a mani.yml file, so that you can use it with mani.`,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			if err := viper.BindEnv("github.host", "GITHUB_HOST"); err != nil {
				return err
			}
			if err := viper.BindEnv("github.token", "GITHUB_TOKEN"); err != nil {
				return err
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if vHost := viper.GetString("github.host"); !cmd.Flags().Changed("host") && vHost != "" {
				host = vHost
			}
			if vToken := viper.GetString("github.token"); token == "" && vToken != "" {
				token = vToken
			}

			if token == "" {
				return fmt.Errorf("GitHub token is required: provide via --token flag or GITHUB_TOKEN environment variable")
			}

			url := pkg.GitHubAPIBaseURL(host)
			fileContent, err := business.NewGenerateRepositoryListing(pkg.NewGitHub(url, token), writer).WriteManagementFile(business.NewPath(owner), matchPrefix, excludePrefix)
			if err != nil {
				return err
			}
			fmt.Println(fileContent)
			return nil
		},
	}

	cmd.PersistentFlags().StringVarP(&host, "host", "h", "", "The hostname of the GitHub Enterprise instance. Defaults to github.com.")
	cmd.PersistentFlags().StringVarP(&token, "token", "t", "", "The GitHub token to use for authentication.")
	_ = viper.BindPFlag("github.host", cmd.PersistentFlags().Lookup("host"))
	_ = viper.BindPFlag("github.token", cmd.PersistentFlags().Lookup("token"))

	cmd.Flags().StringVarP(&owner, "owner", "", "", "The GitHub organization or user to crawl.")
	_ = cmd.MarkFlagRequired("owner")

	return cmd
}
