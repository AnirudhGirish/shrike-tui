// tb_main.v — exhaustive 8-row testbench for full_adder
`timescale 1ns/1ps
module tb_main;
  reg  a, b, cin;
  wire sum, cout;
  integer i, errors = 0;

  full_adder dut (.a(a), .b(b), .cin(cin), .sum(sum), .cout(cout));

  initial begin
    $dumpfile("tb_main.vcd");
    $dumpvars(0, tb_main);
    $display(" a b cin | cout sum");
    for (i = 0; i < 8; i = i + 1) begin
      {a, b, cin} = i[2:0];
      #10;
      $display(" %b %b  %b  |   %b   %b", a, b, cin, cout, sum);
      if ({cout, sum} !== a + b + cin) errors = errors + 1;
    end
    if (errors == 0) $display("PASS: all 8 rows correct");
    else             $display("FAIL: %0d rows wrong", errors);
    $finish;
  end
endmodule
