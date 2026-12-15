import { formatCallLength } from "@/shared/utils/callLength";

describe("formatCallLength", () => {
  it("reads milliseconds, as a Call's duration is stored", () => {
    expect(formatCallLength(4860)).toBe("0:05");
    expect(formatCallLength(27180)).toBe("0:27");
    expect(formatCallLength(81000)).toBe("1:21");
  });

  it("pads the seconds and rounds to the nearest one", () => {
    expect(formatCallLength(0)).toBe("0:00");
    expect(formatCallLength(499)).toBe("0:00");
    expect(formatCallLength(500)).toBe("0:01");
    expect(formatCallLength(761000)).toBe("12:41");
  });

  it("never shows a negative length", () => {
    expect(formatCallLength(-2000)).toBe("0:00");
  });
});
