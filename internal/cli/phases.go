package cli

import "github.com/spf13/cobra"

// addPhaseCommands registers the simulation, schematic, build and board commands.
func (a *app) addPhaseCommands(root *cobra.Command) {
	root.AddCommand(
		a.simCmd(), a.waveCmd(), a.schematicCmd(),
		a.buildCmd(), a.flashCmd(), a.monitorCmd(), a.portsCmd(), a.firmwareCmd(), a.otaReceiverCmd(),
	)
}
