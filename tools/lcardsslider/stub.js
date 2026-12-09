// What a package the slider never reaches is replaced with (build.mjs lists
// them): a value that answers every use with itself, so the modules that
// import it still load.
const answer = new Proxy(function () {}, {
  get: (_t, key) => (key === '__esModule' ? true : key === Symbol.toPrimitive ? () => '' : answer),
  apply: () => answer,
  construct: () => answer
});
export default answer;
