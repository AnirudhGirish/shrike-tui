// tb_main.v — testbench for blink (shortened period so it simulates fast)
`timescale 1ns/1ps
module tb_main;
  reg  clk = 1'b0;
  wire LED, LED_en, clk_en;

  blink #(.HALF_PERIOD(4)) dut (.clk(clk), .LED(LED), .LED_en(LED_en), .clk_en(clk_en));

  always #10 clk = ~clk;   // 50 MHz

  integer toggles = 0;
  reg last = 1'b0;
  always @(posedge clk) begin
    if (LED !== last) begin
      toggles = toggles + 1;
      last = LED;
    end
  end

  initial begin
    $dumpfile("tb_main.vcd");
    $dumpvars(0, tb_main);
    #800;
    if (toggles >= 4) $display("PASS: LED toggled %0d times", toggles);
    else              $display("FAIL: LED toggled %0d times", toggles);
    $finish;
  end
endmodule
