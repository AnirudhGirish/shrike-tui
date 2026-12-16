package project

import (
	"fmt"
	"testing"
)

func TestModuleDetailsANSI(t *testing.T) {
	src := `// a blinker
module blink #(parameter HALF_PERIOD = 50_000_000, parameter W = 32) (
    input  wire clk,
    output wire LED,
    output wire LED_en,
    input [3:0] a, b /* two nibbles */
);
    reg [W-1:0] counter;
    localparam X = 3;
    always @(posedge clk) counter <= counter + 1;
    assign LED = counter[0];
    assign LED_en = 1'b1;
    half_adder ha0 (.a(a[0]), .b(b[0]));
    half_adder #(.N(2)) ha1 (.a(a[1]), .b(b[1]));
    notamodule nm (.x(1));
endmodule

module half_adder(input a, b, output sum, carry); assign sum = a ^ b; endmodule
`
	known := map[string]bool{"blink": true, "half_adder": true}
	d, ok := ModuleDetails(src, "blink", known)
	if !ok {
		t.Fatal("module not found")
	}
	if got := fmt.Sprint(d.Ports); got != "[{input clk  0} {output LED  0} {output LED_en  0} {input a [3:0] 4} {input b [3:0] 4}]" {
		t.Fatalf("ports %s", got)
	}
	if got := fmt.Sprint(d.Params); got != "[{HALF_PERIOD 50_000_000} {W 32}]" {
		t.Fatalf("params %s", got)
	}
	if got := fmt.Sprint(d.Instances); got != "[{half_adder ha0} {half_adder ha1}]" {
		t.Fatalf("instances %s", got)
	}
	if d.Always != 1 || d.Assigns != 2 {
		t.Fatalf("always %d assigns %d", d.Always, d.Assigns)
	}
	g, _ := ModuleDetails("module g(input a, b, output y, z);\n  xor x1 (y, a, b);\n  and #1 (z, a, b);\nendmodule", "g", nil)
	if g.Gates != 2 {
		t.Fatalf("gates %d", g.Gates)
	}
	h, _ := ModuleDetails(src, "half_adder", known)
	if got := fmt.Sprint(h.Ports); got != "[{input a  0} {input b  0} {output sum  0} {output carry  0}]" {
		t.Fatalf("half_adder ports %s", got)
	}
}

func TestModuleDetailsNonANSI(t *testing.T) {
	src := `module old(clk, q);
  input clk;
  output [7:0] q;
  parameter N = 8;
  reg [7:0] q;
endmodule`
	d, ok := ModuleDetails(src, "old", nil)
	if !ok {
		t.Fatal("not found")
	}
	if got := fmt.Sprint(d.Ports); got != "[{input clk  0} {output q [7:0] 8}]" {
		t.Fatalf("ports %s", got)
	}
	if got := fmt.Sprint(d.Params); got != "[{N 8}]" {
		t.Fatalf("params %s", got)
	}
}

func TestModuleDetailsShrikeAttributes(t *testing.T) {
	src := `(* top *) module adder_top (
  (* iopad_external_pin *) input  a,
  (* iopad_external_pin, clkbuf_inhibit *) input clk,
  (* iopad_external_pin *) output [1:0] sum
);
  full_adder fa (.a(a));
endmodule`
	d, _ := ModuleDetails(src, "adder_top", map[string]bool{"full_adder": true})
	if got := fmt.Sprint(d.Ports); got != "[{input a  0} {input clk  0} {output sum [1:0] 2}]" {
		t.Fatalf("ports %s", got)
	}
	if len(d.Instances) != 1 {
		t.Fatalf("instances %v", d.Instances)
	}
}
