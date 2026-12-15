// Package templates embeds the starter Verilog projects used by `shrike init`.
package templates

import "embed"

// FS holds one directory per template (blink, adder).
//
//go:embed all:blink all:adder
var FS embed.FS

// Info describes a template.
type Info struct {
	Name string
	Top  string
	Desc string
}

// List is the set of available templates.
var List = []Info{
	{Name: "blink", Top: "blink", Desc: "Blink the onboard FPGA LED (GPIO16) from the 50 MHz oscillator"},
	{Name: "adder", Top: "adder_top", Desc: "Gate-level half_adder + full_adder with an exhaustive testbench"},
}
