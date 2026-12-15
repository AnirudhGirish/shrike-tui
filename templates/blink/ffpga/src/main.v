// main.v — {{PROJECT}}: blink the onboard FPGA LED (GPIO16 / PIN_7)
// Board: {{BOARD}} (Renesas ForgeFPGA SLG47910V)
// Signals must match io_map.pcf. Based on vicharak-in/shrike examples/led_blink.

`timescale 1ns/1ps
(* top *) module blink #(
  parameter integer HALF_PERIOD = 50_000_000  // 50 MHz osc -> 1 Hz toggle
) (
  (* iopad_external_pin, clkbuf_inhibit *) input clk,
  (* iopad_external_pin *) output LED,
  (* iopad_external_pin *) output LED_en,
  (* iopad_external_pin *) output clk_en
);

  reg [31:0] counter = 32'd0;
  reg        LED_status = 1'b0;

  assign LED_en = 1'b1;   // enable the GPIO16 output driver
  assign clk_en = 1'b1;   // keep the internal oscillator running

  always @(posedge clk) begin
    if (counter == HALF_PERIOD - 1) begin
      counter    <= 32'd0;
      LED_status <= ~LED_status;
    end else begin
      counter <= counter + 1'b1;
    end
  end

  assign LED = LED_status;

endmodule
