const fs = require("node:fs");
const p = "C:/Users/hyper/workspace/HyperNexus/apps/web/src/app/dashboard/dashboard-home-view.tsx";
const lines = fs.readFileSync(p, "utf8").split("\n");
const fixes = new Map([
	[1634, "} catch { /* submit failed — execution list stays as-is */ }"],
	[1674, "} catch { /* cold search fetch failed — panel degrades to empty */ }"],
	[1685, "} catch { /* count fetch failed — keep previous count */ }"],
	[1698, "} catch { /* delete failed — row stays visible */ }"],
	[1727, "} catch { /* stats fetch failed — panel degrades to empty */ }"],
	[1741, "} catch { /* scan failed — last-scan time unchanged */ }"],
	[1756, "} catch { /* merge failed — imported list unchanged */ }"],
	[1825, "} catch { /* roles fetch failed — keep previous roles */ }"],
	[2030, "} catch (e) { /* sync force-failed — non-critical */ }"],
]);
let fixed = 0;
for (const [lineNo, replacement] of fixes) {
	const idx = lineNo - 1;
	const line = lines[idx];
	if (!line) { console.log("missing line " + lineNo); continue; }
	const trimmed = line.trim();
	if (trimmed !== "} catch {}" && trimmed !== "} catch (e) {}") {
		console.log("line " + lineNo + " unexpected: " + JSON.stringify(trimmed));
		continue;
	}
	lines[idx] = line.replace(/} catch.*$/, replacement);
	fixed++;
}
fs.writeFileSync(p, lines.join("\n"));
console.log("fixed " + fixed + "/9 empty catches");
