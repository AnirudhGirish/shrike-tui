// half_adder.v — gate-level half adder (Brick 1)
module half_adder (
  input  a,
  input  b,
  output sum,
  output carry
);
  xor g_sum   (sum,   a, b);
  and g_carry (carry, a, b);
endmodule
