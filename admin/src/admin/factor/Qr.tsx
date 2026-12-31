import { useMemo } from "react";
import { encode } from "uqr";

// The QR code is drawn here, from the address the server sent: the secret goes to no other service (ADR
// 0096). Dark on light in both themes: many apps do not read it the other way round.
export default function Qr({ value, label }: { value: string; label: string }) {
  const { size, path } = useMemo(() => {
    const { data, size } = encode(value, { ecc: "M", border: 4 });
    const cells = data.flatMap((row, y) => row.map((dark, x) => (dark ? `M${x} ${y}h1v1h-1z` : "")));
    return { size, path: cells.join("") };
  }, [value]);
  return (
    <svg
      role="img"
      aria-label={label}
      viewBox={`0 0 ${size} ${size}`}
      data-theme="light"
      shapeRendering="crispEdges"
      className="size-52 max-w-full rounded-sm bg-background text-foreground"
    >
      <path d={path} fill="currentColor" />
    </svg>
  );
}
