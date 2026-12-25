import { mount } from "svelte";
import Atlas from "./atlas/Atlas.svelte";
mount(Atlas, { target: document.getElementById("app")! });
document.getElementById("startup")?.remove();
