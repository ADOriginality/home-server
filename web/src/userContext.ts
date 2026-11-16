import { createContext, useContext } from "react";
import type { User } from "./auth";

export const UserContext = createContext<User | null>(null);
export const useUser = () => useContext(UserContext);
