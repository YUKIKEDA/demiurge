import { mount } from "svelte";
import Product from "./Product.svelte";
import "./workspace.css";
mount(Product, { target: document.getElementById("app") });
document.getElementById("startup")?.remove();
