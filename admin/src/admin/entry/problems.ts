import { createContext, use } from "react";

// What the server refused in an entry's fields, by field key: the fields say so, and the sidebar counts them.
export const FieldProblems = createContext<Record<string, string>>({});

export const useProblem = (key: string | undefined) => use(FieldProblems)[key ?? ""];
