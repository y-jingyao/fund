import { InputHTMLAttributes, SelectHTMLAttributes } from "react";

export function Input(props: InputHTMLAttributes<HTMLInputElement>) {
  return (
    <input
      {...props}
      className={`h-9 w-full rounded-md border border-slate-300 bg-white px-3 text-sm outline-none focus:border-slate-500 dark:border-slate-600 dark:bg-slate-900 dark:focus:border-slate-400 ${props.className || ""}`}
    />
  );
}

export function Select(props: SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <select
      {...props}
      className={`h-9 w-full rounded-md border border-slate-300 bg-white px-2 text-sm outline-none focus:border-slate-500 dark:border-slate-600 dark:bg-slate-900 dark:focus:border-slate-400 ${props.className || ""}`}
    />
  );
}

export function Label(props: { children: React.ReactNode; className?: string }) {
  return (
    <label className={`mb-1 block text-xs font-medium text-slate-600 dark:text-slate-400 ${props.className || ""}`}>
      {props.children}
    </label>
  );
}
