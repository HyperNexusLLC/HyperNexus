// resolveBrand picks the edition brand once at module load. Plain if/else
// (not a ternary) keeps the lint surface flat; NEXT_PUBLIC_HN_EDITION is
// baked at build time so this is stable for the whole runtime.
function resolveBrand() {
  if (process.env.NEXT_PUBLIC_HN_EDITION === "tormentnexus") {
    return { name: "TormentNexus", slug: "tormentnexus", mono: "TN" };
  }
  return { name: "HyperNexus", slug: "hypernexus", mono: "HN" };
}

export const productBrand = resolveBrand();
