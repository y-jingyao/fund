import { useEffect, useRef } from "react";
import * as echarts from "echarts";

interface ChartProps {
  option: echarts.EChartsOption;
  height?: number;
}

export function Chart({ option, height = 300 }: ChartProps) {
  const ref = useRef<HTMLDivElement>(null);
  const chartRef = useRef<echarts.ECharts | null>(null);

  useEffect(() => {
    if (!ref.current) return;
    const chart = echarts.init(ref.current);
    chartRef.current = chart;
    const onResize = () => chart.resize();
    window.addEventListener("resize", onResize);
    return () => {
      window.removeEventListener("resize", onResize);
      chart.dispose();
    };
  }, []);

  useEffect(() => {
    const isDark = document.documentElement.classList.contains("dark");
    const themed: echarts.EChartsOption = {
      textStyle: { color: isDark ? "#cbd5e1" : "#334155" },
      ...option,
    };
    chartRef.current?.setOption(themed, true);
  }, [option]);

  return <div ref={ref} style={{ width: "100%", height }} />;
}
