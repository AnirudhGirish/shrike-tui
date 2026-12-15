// main.v — {{PROJECT}}: hardware top for the full adder on {{BOARD}}
// Inputs a/b/cin on GPIO0..2 (PIN_13..15), sum on the onboard LED
// (GPIO16 / PIN_7), cout on GPIO17 (PIN_8). See io_map.pcf.

`timescale 1ns/1ps
(* top *) module adder_top (
  (* iopad_external_pin *) input  a,
  (* iopad_external_pin *) input  b,
  (* iopad_external_pin *) input  cin,
  (* iopad_external_pin *) output sum,
  (* iopad_external_pin *) output sum_en,
  (* iopad_external_pin *) output cout,
  (* iopad_external_pin *) output cout_en
);
  assign sum_en  = 1'b1;
  assign cout_en = 1'b1;
  full_adder fa (.a(a), .b(b), .cin(cin), .sum(sum), .cout(cout));
endmodule
