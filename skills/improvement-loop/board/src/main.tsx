import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { boardApp, mountPoint } from "@/composition/board-app";
import { BoardTheme } from "@/interface/theme/BoardTheme";

createRoot(mountPoint()).render(
  <StrictMode>
    <BoardTheme>{boardApp()}</BoardTheme>
  </StrictMode>,
);
