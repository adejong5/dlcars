# License

Duotronic LCARS is licensed under the MIT License, below. The software it bundles
keeps its own license: see [Third-party software](#third-party-software).

## MIT License

Copyright (c) 2026 Andrew DeJong

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.

# Third-party software

## Antonio

The *Antonio* font (`internal/render/static/Antonio-*`), Copyright 2013 The
Antonio Project Authors, is designed by Vernon Adams and licensed under the
SIL Open Font License, Version 1.1. Its license is in
[`internal/render/static/OFL.txt`](internal/render/static/OFL.txt), which the
container images carry as `/licenses/Antonio-OFL.txt`.

## HA-LCARS colors

The `ha-lcars-*` themes (`internal/render/static/theme-ha-lcars-*.css`)
reproduce the theme colors of [HA-LCARS](https://github.com/th3jesta/ha-lcars),
under its license:

> MIT License
>
> Copyright (c) 2024 Jesse Wisener
>
> Permission is hereby granted, free of charge, to any person obtaining a copy
> of this software and associated documentation files (the "Software"), to deal
> in the Software without restriction, including without limitation the rights
> to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
> copies of the Software, and to permit persons to whom the Software is
> furnished to do so, subject to the following conditions:
>
> The above copyright notice and this permission notice shall be included in all
> copies or substantial portions of the Software.
>
> THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
> IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
> FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
> AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
> LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
> OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
> SOFTWARE.

## Charts: Apache ECharts and LCARdS

`internal/echarts/charts.js`, which the server runs to draw charts, is built
by `tools/lcardscharts` from:

- [Apache ECharts](https://echarts.apache.org) (Apache License 2.0), with
  ZRender (BSD 3-Clause) and tslib (0BSD);
- the chart code of [LCARdS](https://github.com/snootched/LCARdS) by
  snootched (MIT License).

Their notices and license texts are in
[`internal/echarts/NOTICE.txt`](internal/echarts/NOTICE.txt), which the
container images carry as `/licenses/charts-NOTICE.txt`.

## Sliders: LCARdS and linkedom

`internal/slider/slider.js`, which the server runs to draw sliders, is built
by `tools/lcardsslider` from:

- the slider card and the code it uses of
  [LCARdS](https://github.com/snootched/LCARdS) by snootched (MIT License);
- [linkedom](https://github.com/WebReflection/linkedom) (ISC) and the
  packages it uses, under the ISC, MIT, BSD 2-Clause and Apache 2.0
  licenses.

Their notices and license texts are in
[`internal/slider/NOTICE.txt`](internal/slider/NOTICE.txt), which the
container images carry as `/licenses/slider-NOTICE.txt`.
