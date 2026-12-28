import * as account from "@cairn-go/account";
import * as identity from "@cairn-go/identity";
import * as permissionManagement from "@cairn-go/permission-management";
import { start } from "@cairn-go/shell";
import * as orders from "@shop/orders";
import icon from "./icon.svg";
import "./styles.css";

await start({
  title: "Shop",
  icon,
  modules: [orders, identity, permissionManagement, account],
});
