package cmd

import (
	"github.com/alevinval/vendor-go/internal/control"
	"github.com/alevinval/vendor-go/pkg/vending"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

func bindFilterFlags(cmd *cobra.Command, filters *vending.Filters) {
	flags := cmd.PersistentFlags()
	flags.StringArrayVarP(&filters.Targets, "targets", "t", nil, "targeted paths")
	flags.StringArrayVarP(&filters.Ignores, "ignores", "i", nil, "ignored paths")
	flags.StringArrayVarP(&filters.Extensions, "ext", "e", nil, "file extensions without a leading dot")
}

func newFiltersCmd(controller *control.Controller) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "filters",
		Short: "Manage global filters in the spec",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "Show effective global filters, including preset rules",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			filters, err := controller.GlobalFilters()
			if err != nil {
				return err
			}
			encoder := yaml.NewEncoder(cmd.OutOrStdout())
			encoder.SetIndent(2)
			return encoder.Encode(filters)
		},
	})
	for _, action := range []string{"add", "remove"} {
		filters := vending.NewFilters()
		edit := &cobra.Command{
			Use:   action,
			Short: action + " global filter values",
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, args []string) error {
				return controller.EditGlobalFilters(filters, cmd.Name() == "remove")
			},
		}
		bindFilterFlags(edit, filters)
		cmd.AddCommand(edit)
	}
	return cmd
}
