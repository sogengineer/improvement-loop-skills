import { useReducer } from "react";
import { reduce, initial } from "@/application/screen-state";

export function useScreen(): unknown {
  return useReducer(reduce, initial);
}
