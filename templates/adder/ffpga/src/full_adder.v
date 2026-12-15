// full_adder.v — two half adders + OR (Brick 1)
`timescale 1ns/1ps
module full_adder (
  input  a,
  input  b,
  input  cin,
  output sum,
  output cout
);
  wire s1, c1, c2;
  half_adder ha0 (.a(a),  .b(b),   .sum(s1),  .carry(c1));
  half_adder ha1 (.a(s1), .b(cin), .sum(sum), .carry(c2));
  or g_cout (cout, c1, c2);
endmodule
