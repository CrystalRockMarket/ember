/* Kituwa Network bar v6 — drop-in custom element.
 *
 * Normal visitors get the 40px network strip and the directory panel. A signed
 * in visitor also gets their handle, generated avatar and KituwaCoin balance in
 * the strip; clicking it opens their account at id.kituwa.com. An authenticated
 * operator also gets an "Admin" tab inside the panel with their saved operator
 * apps. There is no page-level admin strip. The admin session is read
 * server-side when the panel opens; no token ever enters this DOM.
 *
 * v6 puts the Quick tools rail inside the panel, directly under the panel
 * heading. The rail is a separate same-origin module and is imported only when
 * the panel opens, so a host page pays nothing for it until then.
 *
 * The profile request is same-site (id.kituwa.com) and carries the .kituwa.com
 * sign-in cookie. It is deferred until the page is idle and never blocks the
 * strip from rendering. */
const CSS_URL = new URL('./network.css', import.meta.url);
const TOOLS_URL = new URL('./tools.js', import.meta.url);
const HUB_SESSION = 'https://hub.kituwa.com/network/session';
const ADMIN_PINS = 'https://hub.kituwa.com/admin/network/pins';
const ADMIN_LOGIN = 'https://hub.kituwa.com/admin/login';
const ME_URL = 'https://id.kituwa.com/api/me';
const ACCOUNT_URL = 'https://id.kituwa.com/';
const CATEGORIES = ['All', 'Create', 'Play', 'Discover', 'Shop', 'Tools', 'Services'];
const LOCKUP = 'data:image/webp;base64,UklGRoY2AABXRUJQVlA4WAoAAAAQAAAAVwIApQAAQUxQSCAuAAABGUaNJAlJz6chjX/DB2iI6P8EqPenau92Krq3tRatk1FUT6yiYGn2F678+wZHQds2TMKfdncRRMQEsKlgw/STn8rKtsmRlfoOJtCAHASgBCl4yJhIt/mSIwAB5/CTJlXX1lT3pogJcBgAaNpQo7INh0Z2gD/+v5VZ6f9vrX3NnDlnTtB1QLq7BAQlbBEBG2lQKVsURekSFBtEEUXAQCxA7FZE6e6SrtN9zszsdbt5rb32NUO8fb3/ighKACQJapsWSDKS7eru2eU4sJK3NRVfYMQMq+XqPxx/AEZOq66eVuFHkqvAuKpRLwF1KWAgdU2dWFX0cjbxVnZBrb8DGFVD6XECN/lHxpQby1BLgTDSh46MdKSL7sSzuSCFCK4w0rAYPI61HUmjaCD9UwHCGElNJF0X42esBiheYEBOtTmMhJGqt2gx/7l0ymVBtpEBibu6g61OMXcweQBSj6BoT7U4YnJ4UoOTXDEvEnRA7eRsAXHzLuJQJnOcd21bhmwIyu0MDg4kSUY7KXQHMFqWrw5Q4eBHl6qFLAbtbsFsXqXESfX/2izxX9v6ABh/B2PQCKSGODzzY6JqDiwIJAEpBmuMrf8uQYhER/+pj4wlJP+S0gOE/70fciW4Shid0H+483//cQ7D6NL0C0HSG16kcUlSGP6fsge5CxEr6ERzNZS9Ztjwa8teZJ8LStzI7I5AgmUz300ffDLn9Y8/6uW/iIL+T9ZbvV8lxYFJxgCUQtKakFGgS60wp/iCDIUEgtSafiLSlH2wKO1VDo1PlCHuePv6Uo4qff3bg9Sl5EilzKDupZCI+IS5AH4/UDiklQLQpBzQ4OD2BX9fyI2p28bUdYBAU94n034q2Kths4lVtGs9Un5sm4vnM7O9X0yNnBgXGwdv3bPzwstEUP1pDchYfKPueKZKX4qCnAENCNnOqWsNdC4ZwVDKdXEUm8lr0G7hBfsZQKPqJoWOb//Avb220YYPl+7gjjexEW9bJuoxi2U5G6mKC0ZNxnIixIQLucqA4tbRzeFGiVpZiYgElaokDWr50tFag6TYwgVjjETzOISIFKx5lszmEPASkoam87aML6jsHNkN/vdS5nEAvgESpmUL/dW9MgkdBEz78yCd51Pg52cvIyBBGO2uR/brhXRaVRnwdEm6Il36lLOGhCFan2mqzdyWipUY3vbQ38LsXGhHCxSTO7/o0Uh73D0vwCNPov9eF/3JvgbsLCfi0Q/DwoPTdprNBfnaDng0dMEehVLspgq9AhEQhbyBEtEFdwygLzlnEi6Jl+2TZlcl95o5ay0YCjYCIOOer1FiFtLFp5gNpDq5wwPwBbSnaTEl8m48IRiMVxAqLBPAi+9x4SVP9OmoEc1Lqbwt76zQQk1xUnIB34VajCz0IC0ThooYmtaoFGit0UEkTRQ+NnvjBV1I9MkFa7doWa9iqXhF4fzPFzx7a/3gxXP8R5fGvyX85T21qvrO7s0kj+OkLuToYiXADdNLlEIdiSi/A5GSkBPnc8l06OiRCFwUF4/Jq+vub1MpHo3x6tpv4qKV7/Z0Lp4n3ujS+Gn2FltrMsWlYUWe/an4Ql9M5JHHSBzJ47ZUdXobTRoBgYBt3sF6d0+tCvjf5oWGqDgGkteTBRfdzkloQyLj9yHQBeEQ0XhogFH0YPOH5JQrydLgfgbI7DMwouIQJNUInOe4kaINk6JI75K4kpSST41enFeLNHlplIzb8XzEIq0DTKrbqGZFf6Qoo3+HCg5ZRRKBDTrYf8iJMYe/mOCYQSB/IB9aerL8rC8npgJ6tcvwfZUb1ynvyz++dW/YAhVfsWrtyuUCGMo+e+zAycIYxumUqVq9UrnpL8wcN/yW1lXivE16rMogbwpc1qhWaUzbsy2NPMIGK1erVipRFWdnnDydXkhedxgEAweFpgDIgmVJsvRlNSqXCWJx+slTJ8+WeFZcars7Rjzx5MODerS9LAEpZlIWRUVYsWcVx0GYOnXqlCmjm6FNwa4PPjt52oxZz88IRTK//AegQfdUt97Qmh8KAbDKjb1aV/C7FvWC5cundQpa5D0iKv/ksBR6YOwne5pqwyd/xYDavlwNGNR49DstZeTA1RNfeOF5rbN+2RRBUg0G3FQ76ACFjs9+JyRI1bixW+NKySwDihSc2fbzTwfDsemnfPsu7WqXDvjGjh4zec5Hq1bN61fDsc9Spb7jJjmkI8V7f8uyKqFLO79SoMNnf93NZqLiTXX8UBLGY9+ecjPr2O/K1KCCcN6GSWu8SNW+/urGFRN9CigSyj13YM3ve3KlqWx7XTAMqEM5f22OAAS7tY2nwGVmGkQ1puSXhAmh5PivR2QzSS17dKpVOqAUQLg47/S6L//2tpTK3fHGlysXvz5r5kvzP1r11ZLHV+/Ki9ENFrjoSO+eGedO6LPPPDtu3KzF7WxtPfPxS1PGPzN2zJNPE+l5o8ONFrRz2Aimj3uL4ns92CYeiK8Wf8WOYz59q1sgJonUmHabX6u72v/5yXgFQNIRQmjp4TbD4si5/u2OYueDFo8fPfoJgMjhR76hYN+HGytyYf11xt6+wWy39p13No0jZgFdKMTiwysW79HRf1bl1jtaJiuXlEiTSqjceuj8L55poCw5VXx9waTx6KLlf/CM7RI3+rHSCEgAkV0j1yBQyoy+AXQDCK168AxUHD2wIjsecEpd92z/TA9Htn0GNggYafkSKiKGz2756psjmqv7yzWYf9JHH/sS1f3PllUuBBqTRKkjgDFTaPWIg4KCnQd3rqQYEBKrIXvLx1+csS/D7osX3tu6YkC5joMVm94+89yGFd8fp1gMDcXwaNQhjegGRIQtJ1SSdduocsptWrs2HAC8pwN/hEtl+5cLPf5QGW3Ei+DyVOr/4bQaHudGVrUXe7rkVUeNWLarOQlQCGr3F6UeqUMI1Ob1NoIq31sZXN+E9YYM8j31YDIZmepKTfjwQqm7hzX1CwaJ364i++YvyYhSiT1HtovToBktIQtPx7ec8NmjFcRe4JoeASBioH07r7S95m9YadKoXcfNh4wKA7TsGSDNJv3mGxZXm3mnjzSSO1m6WbXtNjnXPH2FAYksKdKq8k2z9y778IirlOG1IzxgVWd435zKfcvyw2DOwqwAZ/B3u+s5s+Amj/YqR2IBQICqaM3sHyyqPWvhTUGtNfEOiSKIWLRzydKzsRUBRqWVaztpIwwEfe1In6SmY0sLBzakdrwbjqurNHdCda+9pn9AA/IyDGu60qPvXYWephilHMpO7+UiId3c/aMlM3yEZAYV+vCfO3ogAiK1fL6uiV2mMneARE0a9h0ZTwjIs6RihgP1nr0jQaPLxj2YTlTRyqk7o1Ld0X1SgNBEJUIGr7HxjHevEG9sHA8uELs0BosaVpBKrRfMRqiZZNqOb1f3uZ4OP1Bzw9URsChu8LNVSTj+MGm1v9mk9U/8DQDl62rgnohql/2nbBXXvInnWgHTMjn1nQj30nNcMyDkdCKkOjk7SVTbd0aU0wDcCP99LqIq+nW819OoCORJCCoqHZm0oLprCN1CwT/iBkBDiWOakDtebDWpc+O3ApDpBMq8UNkh5pSzkJsJkur6Tg80hYIoYqBQwlN9jBSSh/RZtrkducxMuOHjWiNT+ExRlxnlTI+KBU6AVPXFDgFOz7LJP84IrprZAUgJqVsAto75kbx/27UzWiNZOMlN3s3P3+PDUUmC4jgbEBL6bAo6KJXrIsQrAOQgnedcrQA5MaFKy7DIP2JSaY3IIck1ZZQHTqcnBhYA+OKUcCfk94NSbkgopShTaOPPfOzRMnLMIlne5HJgumgxr6sbCLqueSimD/VV/yxvV/mDDSiqt19fmp4EQCwfpErjapF5262EgEYkkQVfMTg0bPmrEaDFHhEQItV75doo3CLgXcP8xJmo0x3zF76SYISknML5x/o0c82wnHvepwy5GEAuaEo3ImAQLP2M00BAXec2IuQsXpLGA8N/RvJ4vfnV2jxFW3jI3nTNWaMDkgfkRl1vnl6C5NIgARteP5q2dRMXh2GQa/1UjkU3jytNCKYR5OaRJ1HZtczi5tig0OOjYTJ5NaOPf3pMPKP3UAARjJqUQhy27IS25JoyVi8Pm0OqzTef8nq3KwBYlJxaANpAMZygzglzDr3446HKIALUlz9iFNnkiSQgbgBR/TrXxUTPziQYotqzmpmr18OTHdTsyRTWLgFgwog7P3+nbYTFSr//+vZXDe5h88FA4h66ykbMTSPzS6z5sxkA1PqlRtpIAz3kj6T+GrQfvOn6V2pbkuOrCJFFR6gTHhvimJkBWDK2xYkMn5AH5CCYsbJwyBhRgqNFlj/tifIM177cXRJal8MkxA0onDFDsoGKDavhM5MJUPAiILBo/EOHGTnecYN2Zdg2UkEGod56uMSTyDtDh+Uh0hFt7DlAmsAJ/z2fNU2YM3tpK+kAQw24iSnlqSbaDIbw0KSTaDlrQkKiVgDQLZ9KtpytI9cNJ0h4qBGhQN6owwdjgsSY6dZbx5y7tr5AClT1sVKGIbJaNRGO5gNVea6lBoEPDSgSYRc9mutJjWbW1miJjAjZ93IIpFITbuBUllNFaJcEwhBQJiPuwE2WIke0rFvaaGOmJPeGZzz9acSLRSRjcZCMYriLuABXL05lDhkzxybJPiQ81oWp8sCgSYSIyH6f4UCdvuuPqE+Z2mJNau5p9GnVvWkcYd+LbyST2QaVHVMLENTg20C65s5cgyBIAgJC5OvUGFMXg3re7iEBo/cedwBKbvbtgCLzaCcrOwT70yVOoGt7mCNjjcz8vkPF4Iy4mgAlhzlp+RSsUArIBTeOaB5a7EVlJxqPgI0JQFTKYpBQV5lYmxGQaNjrJuKVBwmlhYWFB2SolJ4BzU0DgdJFYYwLCKP6xUYPhhDOnUEA+YpEJlzRNkKq9V5nDSYXYklGPiSWjmeLia+D1MfLAyJ0ba65E3R/FcovDEl5z32y2Mv8kixlCLlnIgsgh+nUyFwVn7/3gDSQ1O7xBIKrRidIjelFHxB4ELpVnDuWF5ea6tecm7Mnj6ruysv+UvGhMhrMgDB94lZbdj/O1xyQsSUOr8jw0LqGTJTc9QBXDHUIAYnjHF327T/5lFDr+j41iREyorV3HvdQ0rDbkHjSHDr96IoPPt+YzTpBM+zLjcfkWpxdiuU+Qsg4UTGGo5Y/tUZTQiBjk1u7cleur0LrTs2S3fFQe98sdiPTmmMht3rilYmVHFSESGb+RBFyfeYt+xTAP+shRDCYMOv7L7fnQErtm3qX12h0Rd3cDcLfJUgmNux9fuCttw+Z/PU5RA2gdvbZiRTLp+mQSIyZMZDL4w+adIUvL1LAbLLs+98GlZ65TBhwUGteLODMZJss2vrZj4eLfJWuvLWTkOW/0s278zVlCQAIurQlACGyz75lKRiOCDD07npxDVDbG/latl0R8k5nY0Jy4Uc//zvyVQnB2DDoh8nrIwzOafdiB2aQeQyPedWuekP8WmoOTy5dfuCeof173vNumpJoAPq0kYMjRmOTFkUGiEDuFqd0VlqBDiRkvH7QcmqlLCEYFSx76gQLq1yH22+oSFgynw8VCXbJhdAf3l4voMo+XNO0pY7OSy+OKATn+NocpA6fpAIarLh90rd8UAI3TmtCTAQUvLM0QGJ9t0jmBv/uM/bjH7/9cHKfO+YdrwoYevoVitV5fgQkblIGNaqWppPwn+nHWVN8hks91WpEVzIHiFT6zH9spykMpOL3Zx108Xa+VfrWQwhomoLAzSmW7hG1yxffO0Gb3gh3zSlCEhMhgn+eO61A8Jtwdyky15AUQs6KT3bkQiCl6HgYOlwvgBN+NeqYdGZoYRNt7ihqzW1nrLqxDkl+1dYxP4ehsKTw5LcPDtmEYj/VhviF/Z6QQ3oXZ3OFJOa9f+kPxwogLj433YJYLSCgHX/pBBIg6HMrR3QYcBV+tVgjAxLMIssotNk9bjgtNACn3zknOXaeexyEoPfe+6dA1PndOhqJgeq2LYmSKwhIha9u0cxW7h+P3jbgBvxhytlYXClaLCRCeTR/eaXA5eAs1PjNEX7GwDead38EQ2YpPJ/3nslElhVkvffIUSQE88Rx64aAXoqvdjkAAU8ds2d62uy/nVWAxKsE0m3r256rd5GOTF2ab1CAr0c5AI5Fas89W0QDfealME5Awpx7vrGpTE+H0fIADj76q7BAvx61WUmF0I0NwSwjRn8Oi8wM1o1u1YTt2htjCkr6B4i7wqJfHqhOxwq9WFQIXjYU9lUzkqormpMhzHtwsZjG6Bk+wwiVvcaBQLyZDObu5zjuaG2Iq4YnC71NKMT4aBas8xZasExcBdiuEpm2SS97ocQmA+nX6ZnIjLlJfv1cAZDZPFXsaPFMxFR0KuKQ4a1k7ifkJYvQ2wtCHBgV5O3OsokADz78neCdLrtGkTk8JU++DqKS37nd6BcBpk2wqWNbcV1mT/5N9LXumRPI4yP890M3ay4UsUmJcpCDIMuCef7h4SNeS3eYCRZwldQdgm0o3GvudmxlmAGgMqTDorRLirze9gvjEbhf/GhYvvxc0Yqm2rDidC1rHs64kCn1pEZj/bov4h5jc2ed/cJOBJ4wixQRDYj1k8+ht/ubszOPI5DJTUt/UkIs6Ls8/l8ZUMjJAE+O7NKsds3UoCKtfnilCMmL//yZ34BbX/6BFZP69T+IACROE+TN/FaEbV2LBKad3Y9aBq//m/HmvoGr7smzVHJNCpl9IH7xmeSECH7+kMC8oNMl3mIGUHtql4cjnDczLZHaP87zFYolL9WfePo05zdwwWIVAUWX8nrSJGE6nR/gUSJBru1uwfcyQ+KHkzUhFAIjVEx4oPF5fpGja9ObIkUyxe7ZeWhQEn/jGZ6duY9nbMsZ1Jq/LDzZH+aDZLBuKXIZ0MLq7Junkqq06NCidtkzs88BeVuGp6ZszNq5fEr/Hv2nf5uXCDZ0tW45iYytgyRQLRkathhovvIyMLX75sOyyraT0CF9SYGFN/zxcTQvAI0rApj5RH8zGlwEBnR48UbPew2dCPnBnKt73l+y+ngxIKBYhDVw8kAOJHsu06qTNqS2dj9pYRw8L87c2krVhtw07oeIqNP7DzYKutOB5+sCKAREUlp46JAF8NOPAZHsmYbe+s5iAonHCeG1+TaDq/eKsVQsb7gVHCNVfqjCkX2HT64qSaxaO22j95Q2D7qte9/pP5W0H/bSsjk1CZSIH/omXUQMNlUR7oqApj2vEBXLExGIKi9pQWZGab3/klWtJhkFIKktm63OdwnL1KWvIYoAwLGK5MjAyJqYW3V8JXkfhv055QVc39VvHPn7u81ncyOex4aATCFKPLJSa6QS8pjxmxF5mkA56OIqh658uxQAX6OBapC733Vi4Ld8YcWih9uVQTo/twBCOF+Tmz2yvolc25F9z52wKP+FdciMopAaEn43t1jIUF6bFEkDm85sAhKoSldmhkm4mYg6jEyEkuwzR3Zt3b86C72HSLu3Vb571ocrl74y6uq7rnEnRFL6astPeqkufaRDx3iHgAoVEARqJ4GpgkGfy6pVWuLVf2YhkKzCNSEJIrGWy2a49ibm2V62wbn9MHjXvi3XETEjhETxjQbnnzqy9fcNZ8QbEIXuwWNFhJKql0kA4IL0IyXhCDg+Lp9KqO0HQMapymPJLwVEAnpc3dtfWP7ZjJsrK31+Xgy9bmIhUli7UoiaCBHDR9KsMe0df8wNj783tpHdky33kxETgkCHrebC20WSxJoSEDFggNIBVMFUACrKWf3IiShSqvfBirmP9mxa1g/g/5cSRN/HLcdJ5cqbGQCB8lA3CbYjj82VdVnACAMAC7cRWoF35qMgfzXJNzFQuzvZqHXjPFiA5P2HPix5I4iErmd2OyTWA8rb88t366Unu5gYFwrWZbuSKaTL4lHitWejCU0TFXzw8yZmljlyDfmqdBvz4fLJX24rOh+X9D9jBPvTmyUsXNM/YeYMy/2knCJ5WFnHiqXEndJebPkUcrD4Sj06LYtCXa+rGCA+F+hHi+MsyzFYSpBEKjBNo1g6HwUaN1NWJSXxFpwGsupsrmi2rM04KnsNUd1HZWjvRACrvr2djArJzCyx7ej0n+asNb5ByIPQHFESfCLZTneXdwjIcwNkcCJ/qdHJBUKuRIgERJTUfuzJFa/vOw9SbJJioMi7f6EQIbioH3xqNSC3Yi8pOyRlSNrWNSJKSaMOtItiw4+7ygeAhoOI4c+oRJOF0PE2KoiGOSEbwonTLP9EQmQoyPKAXlAoQvjRnh/JUhDNfFMoqoqzZixqLifP5o2g3F2LX12Yx6S17NbTHogidDxoi3tiPnhGaLoigDABfL4owr6DERMQsX6VXjf+l1j8JrIwEFGM5j7EqpQgqdjmEC3VeqDWomFilJYessMB6dRE6QzPqtiKATPiiHuIEIVXB62jRExeGqCxsy28clYl0XamwG48iiI8VBuJruItT79aTwMB26nEOaw55a1ZmWb7aPdCnl34gEiK3+zdC3G+/vf255ZG0OUUthhjmR6atrQkxheI0RXJ9/jkAANGkzzz0Q/IIjF7xy7HeNETA3e4FcE4EZwsLGNQIDVpuMaz+Va5xEJWhFRwUqInpKiyRSDvoQMVDFruff9SjgfFxVlFUUicIuIMWpIOR3vf1WFs10QiXpUZLCIkPzJpXK7rBA3HSKTJQ+JoJdFCAFJSaBc9+Qr7Ix8cmmq2JUwKQp2X7vfFYjplBB2jE7h03cJUMwlmk0Dt67fBoxsk5UHxMokWKYnHeSZLGslyHTxfnSvBlUZ2Dp4VSxI9ediXTWvK46QT068DLWeS8iR6ig96UEoiid4ABbPk+byZMXgENgFFvX2Uu7lf21KK0FyqBOhGHrjvjoWWwRHytvhGSwX/ConLICJj9xEwCGBL/90MLa7d0O4VjD4ZLzK+cmOvsN0HRP+mKTYfayzqTGJaLGb18bAcz5uwsis1TnSaDdK9vpHcuaMogDvt4z0+hKFydYHMTtQpizeEiEW5xaKOnJFe0EKAfJchAoKSrUt2gAx8Thy6pMoelJooQpzRYqteRNH1r6TAyINYsmU79upaLQBkOOCDTcH+ZTNcsKjv/mTlE4FwlvBYSGsi5EkQESokDQTqyLw1ZOSQ2O6WbnWSkIgbJPZ9umr/uJi+gxi9g+BzIxXaBQWPL5AyJHk1KrvTxnESYeFJtooEEDfv3G1kUiA0qnDMY131tZYM7Q2w4fS8LrNyUOIYP1fCE0JhWJGCiCUeOCX9koKNPKh5UEIsOQxkaQ2jmTG0cqET/WSw03sdr25bJVHxot3ECHSLlj/btilP/+4FLBWkazQE+PHjRcTbYmY4AhvvokLRspPa5ppONVJ8/AYi5rtLddEjRX+N0W0w4NUUQiQjLwSD4MB9vwOSF1CnglXl26PUbc4p9/7RlkNkQ3HAgCBdrd7PHgNoWxRBU+HN1vwILDpnUiE5cx4ma/JR8J7Ik5icjkH7r9srbbrBnMMA/4rQzNOPFiUr0xkCRCGKsvJAav2mV3SoguTWyyyW7uBiKznDqN9OFSeYyeDqXhkSL9nYyQLkq1ivZcf21dwhY++RqjaM9bTGAozavN9QCxgkAeDfQ/cIEv8Cp0NyrkVXtiAJ+ORpgLDIwXbgzWdqkOkqqSZ4k79OJGL6xvT9UeaXexCkaVrX84wHQM/zdPIcSrzt7R9attbCcsajR/5VCRgXJCjvL5ZTaqbItq8olKw6buwxaJwhxjcZ3D+FuyMEp2mgGJAZNcSCsg+5GO6RTOmI/GyvtXL2BBIFebEcX6/v0HKAxopMqB1jUSzIyr5xF0n5mTsDI1n8SI4lfQOoXdtfZJUalKyl/nZn2tyyHv7Z2tMVua7++MujQqsaNtEEyoXG7X6kqI6qQlvCAgjlD/rc6yomDx2c3YmmH6IqvZVF8QMqEkNGcg+w09hJARMZoV6Z06JqdpAN2UwTqtiOxhOPjUsQ3JUNWAJHb4OEftHXiSMdSRiUKZNjPJT+wbNS0JgopwbGVjoGUg9PSwAzRHWu8DIgMPMpePIt8rQCKgwbniOq1zWEJiuE/ipBctDaQf53YYc/aCxeOul025J9RVaVbZM++4O+VysiUATh7/lcicWiZWI2ZZclU+qrgRke5PECxT+FxMAHdLZ4ua4XubPI7Rb/HgaATK3AyJTqtvpGnIR+dcnuSggCiGKr4oWbriT5jCCRtOo0WSfIJUrwiYciGx4mIC618449Mb4PTX6/h+AryYnxzkjRf7z8/drC5GDRs6fnltGC1N47t3vYqAjplvvmlAhq/2SSRhNVnVnnzpOHQfz+YAMNgOro6/P9T9+rf3h3U7E4sKW63ZoAXz8xu8XgchoInIO7DOeSrM8g7ugiDsSUl0psPZGv9dVJP/zhZTH/ehQF6RozmgqoBO3GlZP41IHf2B9YEi+9EGbA8FxTzp3DfNbZIJIsQJRKrBM5XCCDZJ+WwghbsyJTFBZ/GlAlKeLI9x8lkTD+C0fnWPOocW2ZP9ZHjKGolXrgNInyvT6MM2MszligRU1GFysgjQho3LUBECBkrt5LLgCVH9tTIxcCvftYyfTHlNEH+6tGZZiHwChEC8Hxc94wgknoPqmJeBus2w9kipDMy6GlzyKo4m9mrW80tbsPhn723eK/ijgflbr2tjBFKjyonnjqzNB2PgBarhDI5fb6jjBt1UyRKfulOZly2E6dfoOqqj19tyJZdeg7MHkJdId5Vzrmo9Jbnm0CLFoWuv7sCDtsEA6aCKnX6JdyuMoNfLKSkInw8hMSQ4pK5afdEvlz4R+F4mmV+iQElFEirxHBDYIukVTptmkSxdpl3bQwEyXzZp6VVabXg82dA0PWcPWeWm3vh5+dkLAqfNKZkCERpEdi+nXdeAaJAUmZR3Y+uBoRyD/shjiphk13H4DqS6/Q4uutpszkPpXcF5V6at3SX06G/aUb3d67DPHBIzfV/C/yDMuCWeOfdG9rBSdeWZjR9rUO2q1k8NnP3tta4k5S53sIdETp5Ls7zpvw0ZWDSsGhPwEJQaso8oRVh+pp3jcSYMnyF7aFTCXU7d2nviKCaVPJrvD7pxFRaKHjkikdKuVFfMnN+vUs5eZmlIP7lzLi4wc7S1YTxiyfvytHx5W7/N6uASFrMP806RCQ3IKj0L1z4wDTV763Md889Hi4oUBJB4vRK25JpiRn5PBFOeAr06D8jkOYdu9rAUQCHkP4p9fW5JL5UpCr7u6SqEEteJDdKVX59ArthNbP+T7DAAs+PC7B4IXQ0Vg/9CQPDMRCb96X/VD7ax4MkLnKsGDkEgC4dUEZY90ikDox8GeJX4y04+xTx4qCFaokgRaNqg0/2mPQbKjw0NxxB2b+rnqPb8UwQJcfdvL7tzaqDvcHSWv+rHy3wb/Nfjmzf6Xl/GiKxAjtLe9b+oyRFssIj/ywev/ZQvInV218RdvqjnYzWHvHCQ+lbPgcpCEnqj5m+Vdni+Kr1ChDJJYTXriXMWSu1oSmcwr0+eTwieKUGtWTNHlJgmJ1NJ30YQ+3KDz79+/bT2WHVHLTATf4BaqCTUBAJJlAZSh0UrJH5aav3lRSvXG94NZRW6DSB93cVJAxkcpc+8u2s8UYLFenbfta8ZoA8Uivba7uWpCAgCpv0+8bDmeWOCkNbu+dKN3X7I7+ahF5AuMwl8Xlo642poo2cQjfH+VucoFZD6IB6Obz4+ATHndgXw3GRTIM5rx1GsninSK8e/zo5rRzpUc9UJH5JECCqkMn9ys9u204IuyHdUaGZ73+eUGAB0YIUUi/u7GdNhJE5qwkNzNfB5JTEn1EwMotGLbUg0LzdivRBWGFNtJLjsi4Xf32nrEJf5tWXkIkKnu5C0DaGgSRTRSJRp0+q8BGD1UkLze7WKVUTCQyD4Dw4CbDAZIlbwLYH/LxhAlBJ95EpEBD+96TgXq9Xc7gY7AqUpAfgriEoA8054w8+wIgJLzdR7MNVVFBdkaxP6V8IsNi7nDP7hi+Q28SxkQhQvzIjlrITm3vu4MlWfP9TqxOZNiRx8cVWvvjTLxWDkfIiPWSFUASpMHAsYp2Q6NxtySIDrSqEixT2S0TzYFJ7tfqtZ9yLSF5FfwzY35FbUSGhkEEAn4LuMJl9+V7SH3HhDMIhCj8dARt+iIOQKD2TTxtUGxafZuWIiDQlm5JjBeAYvM6Ct+sR4QMkbklEptYdVy0Qkgi8bb0Si4Ju91Ni2Wg6vpDED97BA8MDFC0xoC/3pmO1HlpJcEiMscgkerv0mP8TohEbI3cAUKFQDfc5zfIkDBz1McG6bULq4IhBLj/rkVMHuygkZqQnvr2uQJkQoEOfQIeDuyjEdAg4ua1RiDUjNptyrlefweGFEmNItrz/Wr6NPY0or1BIRCCPT3+8dLL8qnsiVPXrohMUqCYPmGNCZm/cHFpgZiQrJiWTmWGKNRwZV0euSUoI17ctcS6BaPkcO+WG8GgRYk5NSEbqc6CLgRgpiJZQpPu6M27IO7lkZa0LGC473OK7YkRihKq3tjyhGAo8sr4YgPJeXqij8XGmJJH37VHmiceJqGXUhH3TDghOvVyYmRz2r8+OTgCm14FIIwsocu+Kw0kRRdb+O3XH4uXBh7sZQKpX+9K86LwOy8UInMu/lM6EK/Zs74Qf2DF+6OUJRmSERkEccMKxayj0I3LEl1cHr4tKIS8V/cwCjIsEcpnQT6ZEwBCEjAZQIUkQKC281uyFGwdcHsE5GzteRRKreysAW0iAxILXovBr4lsuF4cILlJKSw9to2UDn4/9ISQSOrSq0x8JN3ksccKTLEyOIRJyYkI8cz49d5ykBC+mDy5vEYQqkLHsTwtQogH50kU/4oUcV8eRpuwcKb7w/GQopj4I09+6o2n6NVX3Qt342X5nZ72TokI+fz8m9yo5AyRpZYZjCPkLMRWB5HQDUSh+p81JWBCAqvpyCJ+HBqJ8F6YIYltxQ89ta1PBCpV2nVJHV9pC+ChAUOYO+XVMPhffkADkkQkgoYXLKEYiKcr8KJkn1OYML7+dzI41zPikf6rUTJ488IK5CbB2e+67QMw5eLkJTgEYISDZDjZN2U5GNIkJRch8Z90PzqxHjGjPAflKOTQLigpvXYRWlM0vj1MXrrKnTVwUipJaQkpIDszs3bqT16Pr/KfG3dMISGKHtHE/nvGN2EZ8viYOZ2BuB0mZEHgjjeeqEUkxAwQImkIo7kZuz/f2AyKLJ6x+IOpeUiuQiYUiq+FxvTp7zbRYIsZEhKZoPmM6/0EIpMAiHh89gL3+LbOrFviXBRiTKJhVfzOv46jV9EhADKI0YwNmWvJJYE+VHlYUIPRARaPfU1ehP7xYx3iqASUct/teSiusWWhvskaQW4Fc1a8vE0gP1NQ1uBCOi75wZIPB4y7LqB5IASIqFBIGFXaUstLWDOwLBm5wLFiuwixeOGQpzoFSHRPwANWdPi9944hkMdq8l7rszRbARHzD9LShOMfvnkY0EK7Y8SkHomEZPms6Mcpe3f0JBYXwf58IPinMMW0mbMziithswd6VmaAJHtGPPX6m5lonvfnnSPBySyJef1Ds1sxGoPDZTh91iCvPOL+VCIhMoku6/s5f4fRxa0wZHB9RwOKdMzxyQlPpSFFr+J33mikUDi28ACg+O6zd1GxQmXmEnp/dJaFvsrcmwLoEpILVqRRPgI78uJtD7d0ANBsBYs3zV0p/kv57T/doQyPu1aJIwi0dsiQ4bWBOC0oJRCBKvl7cTzIkEdX904yEE58HvJ2xx7+vt8d/VvEg1AGF4YOr/xoWziabiJ/3T/k+zylEPi3M3CMnPp68YYSF8LytmdUz/sv9yOQMHuh3fM/TocPXqvAoY8sdBfb3z/3dIBxhJf/Gd1gxLcd2L2KsmaV+9urv4UNlswPZ5XmgszFGSLeL4Mm3BwkQBMF8ezco8IWdMV911VUZDAiW61IWb+994v0tFe9fnfW8QG5701yzPmi/8vZQLF4kPDnwOvKOj50Y1LGDCK6FogQlUOaSOuc79Y6Y7v6SGtQSLT3i9M2eKp6Xd34f61HNAAVfZMdQBHKV/BB//t61YwzRrbk7OavvjpBIlj2U7fXcRylI+GMr7eCZQ2mvdT83p5VFf8GIuOVPIgFW7+wn2kOzz3gzqrWkPPdT14zhtNzU2/o3aJCvBSLLj635bufD4Qxyo7ylvcbOG9jljakqCRjz0/f7izyZi5j0d197qyf7PCYI7l7V3x2QCOtGHFdoqvcL39nd49P9KkFoJTCHR/kAET5ScubujYs4zekqPDE2hU/ZwhY9P79nUr7QIMT+m6FBXjH8J59W5XxGSo5s3bRD1qiCrbqfm29FEfgCGUeXvfNmmwZ3Ff/pmublTfOSwLokhN/rhj6SwRj9KTR5udRXEsSj4DBhhvCK1DonAwskZYQUCQmEUwB7BtXt8vlNcrFQXHaP1vX7smzUBP+86Ji0KTtjiCyeXSz3t0bBBlPpFgjKYik//3NGeUhwZzP1pUwAB3xHDEAncCkGo2aNEwtG0AKF2ccP7h7z6F8ikU9acsfvuXOp95a/keyDwtPHNi5a7873UCezNHxlyo1adH4sooJkbNH9mzedlq7NCUrHLca4qEQHJ6leGPhWLhWZeo1bXhZlVJxKpR1av/WLUeKEAVaLPpMKeXWR2FCi4nMxaUbt29TvbQTKUg7uGXT/ny0cDkVGjZrUKNKgtLhoowT2zYdSAt7WJ3JtRs3rlmlbBwVp584tnfToeJsb2EDoj1+VooGL5SmCF04ks4ueuQjy2ogkpHYfdCbvmCiH0ryC8IAZqyxOSUJJRsmVr2iY7Na5RLSC+KywrnH9mzdm4Ae5zVCFKszOXHBpADqSEl+YYggZm/hUz+99GC/3gEHi/OKWAdRIOtTP6IvITkQyckXfUVYAyYHUoSMbmOVVSAh6Ffh/IJiDfaFpNkceoqCMv/EuMSg0sUFRRHwtv6c+KTAvyopKoqQ9+HzJyT6KFRQyFYexaxbg46igSJLc7EyQ15+VFA4G7ynHnUwkaMfO8mVq1fadwYfr55eHI9RhXihv0UKMmKXfCiHDWsU/dL5ywqRKLZZl2REQyhPMJ7f1oguuv/EIwJeGGMWyeIvffvlYv8PVsY8wBglfsFbof/D/mdMHPif8e2S8h8YRQJS8P9Ib6T/l35HAHQRioBsQqD/QS8X0yTZHf4P+gki/zMvvq8TiCcM/7f9PRffMpIcexD9NxkLEgAQ6JJ5n0vnd44AtH5khuwCxU0k/bS0k7LPhWXK7q2PixJUa0g/+MrMJtlKULwzJ/zdF0vInR8m5MhfGm4t4l2/AK0jlbzwySOToVzyzluLFEpkd83+cWwVYPaZIIrZf/TEYw8ZEfxy59Zz3622YNQjZEqFClz56KkbkzJFVlMXA6tCiZizAoFGYGZnIcgGmuHtOrLEcVDDQ50rvKQYQgzGV7uD9N+bCBrXPBLAnyDFxWS7ASJsdISj8US1O6lNUYhWeoGjRhHUfXDwpojAdrAbK1ppVyD/qfTwGh7EYMJaBvmhQPW8RNMmIgtpuu3XFYmZBrNd/5EbRoTADAHJZqf6HCSYT6OBRzmRjAQyHlJOuQKJDfnZiYPRQCbPCYAYEoaRzu5TwmpqMGvaIbirkGnspbfj3/VgIUNGwYQzY1CPvFTOHgVgTGHGwIyqBTKinu3ezHm4rU8CKbM17S3vMEXedljOA2uRjlauHBaLgJExFbcEAoyskxMr5LoxYE/aewBWUDggQAgAAJBIAJ0BKlgCpgA+VSiRRaOioZSaxGw4BUS0t3dOEj2Jk4dyp1qXaVfwA9yV9pP4zXq7WM+lSL6V9InQ+1f7dHZHKlBysjhUxPId5v+E/+/ANB1FqFtIqrOi1C2kVVnRahbSKqzotQtpFVZ0WoW0iqs6LULaRVWdFqFtIqrOi1C2kVVnRahbSKqzotQiSAkRW2fIveLSHal/qPGRVWdFqFtIqpjAHQMI1C2jih5k8fIRnZoFA72pSqN9vqiduvHbuz8gveWJYShABNA2DKjXhYQc7f3R47WT9dF2XR24TpKpjVqOzUuaK/UIs4aQqTbQ1mhiRjmuEvbmtDBaGKWncVKohbJn0VpxBgpcmPEBb5AGpCySmTIgHZduVtO3oJO60+emcMiu7qhQurqNR7EAFWsx20sBX4oBwDMJoOelZcY/AmZHfW8K2ASyZgIyjq4Y3ksABYCBOCWDgnu+sXCgXPMDsElSFcDgBqgR2eGAKYh3lwDOW9/vU2Qqr+b5aJwtC3uBSM1zFJdsAbpY4+VJfekGKiubM8IoGY44kUEFqFJP2Yku0B4o/D9CXVieI+eDG42l+8nI0ccoJJ56HI/ecX2EzRrp7HTCQkTnJJlSxEPWRZfoB6FyV/0a7jUEnxQf34nIqeGDFouk14AzS3fNmAt37q9K+Y5wYdMScCMlJTVZuFcyqzVaUEiHPbsxdxsZm0znlkYheFyChb5tbSKqzotQtpFVZ0WoW0iqs6LULaRVWdFqFtIqrOi1C2kVVnRahbSKqzotQtpFVZ0WoNAA/vifwAAAAAAAoNODPyfj9Le//6IUYbXVso7rn3d+7AdeNfbjNN7JXAgDNZjMY4kKPRpRCqcI8nC4clEPy+CGeG7fzKoSDSDa6rKe9xZ8ABBQYdKW3fYldzYZJC5pgGFYsSz4K+CVlXLlar0x8ls3OspbMAsRKkqTzkRmbNqICbQJ93SkezHqK1afahYsrGAS0RsYwgHD1zm4V94kd2sgNatcaWwLEKWPfmMpNv9615I/JqSoSEusqku3godBOw+fHsrmqm2bL7uFsmT2ZvD3NBtDv9azktxhtjeSlgWIkHgbZpLYr3ost6U+GuTxOJC6kKUUYygpP86YF6Tfmj2SWNOVWDteqa0aDjjLblPshAjbEPioOeT7SAt37Hhs3Q3LtuL8dyNQRoIH3XDR8g86e+vQ0/GasoD0yteLe5INwiUR51Dgszcj98eYjdaULVpQ5uK8GS7CqIedixHAlYBN/38n5rA7lpnbJowVhBM3WwfpFnOgeh0Mf3hic3BhE3rd9hUYnNsq//C+coGtug0eHVQOQsyn2srJnV+hoImY4dRtoqPq11pb0DbObBP58IT3WxkM4ZBbUdB6N3LdkYHeWSKGAJX7ndHtYemUxjAfAAvLWw0LhV8tCoWZ9dI8rybV9ex0rf/kPY4o2D12fqdcBQBleDTn3uXbg64oWmxj/M+NE4E5AS47wgdQZeQ/YyqQEFH4gBb/27LVhFj2jgqg3Q3LmSymxcHfkq2fAz77697eQ0RFjo0qxDjWhJkXYJwhwDGu5DTudQQ6IALMmlq89m4aFT1WB/nLHgNJb/GDXPsvVbQC825iCXztA8//0F6gf8ukrEUwC4azBCTkzrUyTWRVNOuy6f4Q6lK0dzU4jHNHzXRtrkJbiSUogexQ8vD0yAor6xv4KP7/5l699coJTeLKwWKjgwkxuGhF4MxFqNlD2lFnUDFNddwJwpG0mdoY1kiWN7g1FXtTlPx9tHFK9X+A2rMC8m9wf0RjM/f+KRor1sW7DvuvGlCFq841O4n//50cxiIDAgl/qae9g4f9FVOrSmHYihXnCkirAdwwDmvlR3i7tOh5D0Kz7AgqnmU8hKzXHgRo5j/Y8czlaPCREACn3ATHrg/t1XDZHugt7wuI4WjIIKG5nL7gn34fUMALoNjIHmP2EOTlUJFYuxGvR3snZUg79xeYHNRsDxo8LIrQAAXyy/uL6OSc5920zntZ7mB+CSU7ulpDx5lSns1sLY6K04oyvvRYqxg2K/KpUDgw1KxNFDMIS9snbsIvoJ4TzJFiVBTbwyk8wVKCuAhClr5lx3gxFvzMDL1Fbr0J9PRtDIGtrrcRRFTRwYhaH5xiXq5/wj2KAkiriLSG0AJVzQVYpqLmh8A6Zn/9q3eDgXr/qgY3s9M8iHHD/0OZ3/8lrOxV/iAMMn7OD91C/oJpf+1zzh61hjC0QEyi/WUfMALmefJJttrxVLLZjzT0ZOS7w5Sr09LGB/Hbf4po88cq5xo/9FItsR2xz5toTzvwobmbEpCKmD7HKxMmD29haJseOnkEZu0oL/vKM/V5/YOMgPMsE1PaRkuiv8TWdRJj1XFuLRt8WaITVoq7SfgEFA5Pb0nGwH4icImT1XRYeiFYptVeg40XT1plTsD55m6A1ukzIwL5l1+OeAvixuossE7eLjDKCCZu98CwIHysTbyhOLmih/ndkF8WvvAX/uXVqBiBDOPo2KZSqp3joErvxDlaZCdB+iXFJydfD/DAaAYL2bR00PeGVYbgI1T9nivGUeod1gLJiPSCOKd0IXiwprJU5oonbsj3qTmhgR+rydlVU9seojYpTK228oI4dWIB0ARWIFmg6Don7E6LqZyoWBESwS4UG979U9NUAiC/UR3zDEoNyS7dM4lMCyYVFMUkOlGZRvI0XXbsyEnkiMH2tfAa3dFnnss119ElC/wx18n/kgw+OEjFJ5E6ugKz7hDQAeOSQOOj/p0rnlZyBqLw61iWDliOAfAMPgZjJ23/bmZAUVqw/6XeqwAAAAAAAAAAAAAAAA==';
const USAGE_KEY = 'kituwa-network:usage:v1';
const USAGE_WINDOW = 30 * 24 * 60 * 60 * 1000;

if (!customElements.get('kituwa-network')) customElements.define('kituwa-network', class extends HTMLElement {
  connectedCallback() {
    if (this.shadowRoot) return;
    const fallback = this.querySelector('a[href]');
    if (!window.HTMLDialogElement || !this.attachShadow) return;

    let directory = new URL('https://hub.kituwa.com/network/');
    if (fallback) {
      try {
        directory = new URL(fallback.href);
      } catch {}
    }
    const root = this.attachShadow({mode: 'open'});
    const link = document.createElement('link');
    link.rel = 'stylesheet';
    link.href = CSS_URL.href;
    root.append(link);
    const template = document.createElement('template');
    template.innerHTML = `
      <nav aria-label="Kituwa Network">
        <div class="bar-top">
        <strong class="bar-brand"><img class="brand-icon" alt="" width="26" height="26"><span class="mark" aria-hidden="true">\u2756</span>.Kituwa</strong>
        <div class="nav-center">
          <button class="more" type="button" aria-haspopup="dialog" aria-expanded="false">More Sites</button>
        </div>
        <div class="nav-right">

          <span class="you" hidden></span>
          <div class="acct-menu" hidden>
            <div class="acct-head"><strong class="acct-name"></strong><span class="acct-bal"></span></div>
            <img class="acct-qr" alt="Account QR" width="96" height="96">
            <a class="acct-link" href="https://id.kituwa.com/" target="_blank" rel="noopener">Account</a>
            <a class="acct-link" href="https://id.kituwa.com/kdrive" target="_blank" rel="noopener">Kdrive \u00b7 1 GB</a>
            <a class="acct-link acct-out" href="https://id.kituwa.com/logout">Sign out</a>
          </div>
          <label class="theme-switch" title="Light or dark">
            <input type="checkbox" class="theme-switch__checkbox">
            <div class="theme-switch__container">
              <div class="theme-switch__clouds"></div>
              <div class="theme-switch__stars-container">
                <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 144 55" fill="none"><path fill-rule="evenodd" clip-rule="evenodd" d="M135.831 3.00688C135.055 3.85027 134.111 4.29946 133 4.35447C134.111 4.40947 135.055 4.85867 135.831 5.71123C136.607 6.55462 136.996 7.56303 136.996 8.72727C136.996 7.95722 137.172 7.25134 137.525 6.59129C137.886 5.93124 138.372 5.39954 138.98 5.00535C139.598 4.60199 140.268 4.39114 141 4.35447C139.88 4.2903 138.936 3.85027 138.16 3.00688C137.384 2.16348 136.996 1.16425 136.996 0C136.996 1.16425 136.607 2.16348 135.831 3.00688ZM31 23.3545C32.1114 23.2995 33.0551 22.8503 33.8313 22.0069C34.6075 21.1635 34.9956 20.1642 34.9956 19C34.9956 20.1642 35.3837 21.1635 36.1599 22.0069C36.9361 22.8503 37.8798 23.2903 39 23.3545C38.2679 23.3911 37.5976 23.602 36.9802 24.0053C36.3716 24.3995 35.8864 24.9312 35.5248 25.5913C35.172 26.2513 34.9956 26.9572 34.9956 27.7273C34.9956 26.563 34.6075 25.5546 33.8313 24.7112C33.0551 23.8587 32.1114 23.4095 31 23.3545ZM0 36.3545C1.11136 36.2995 2.05513 35.8503 2.83131 35.0069C3.6075 34.1635 3.99559 33.1642 3.99559 32C3.99559 33.1642 4.38368 34.1635 5.15987 35.0069C5.93605 35.8503 6.87982 36.2903 8 36.3545C7.26792 36.3911 6.59757 36.602 5.98015 37.0053C5.37155 37.3995 4.88644 37.9312 4.52481 38.5913C4.172 39.2513 3.99559 39.9572 3.99559 40.7273C3.99559 39.563 3.6075 38.5546 2.83131 37.7112C2.05513 36.8587 1.11136 36.4095 0 36.3545ZM56.8313 24.0069C56.0551 24.8503 55.1114 25.2995 54 25.3545C55.1114 25.4095 56.0551 25.8587 56.8313 26.7112C57.6075 27.5546 57.9956 28.563 57.9956 29.7273C57.9956 28.9572 58.172 28.2513 58.5248 27.5913C58.8864 26.9312 59.3716 26.3995 59.9802 26.0053C60.5976 25.602 61.2679 25.3911 62 25.3545C60.8798 25.2903 59.9361 24.8503 59.1599 24.0069C58.3837 23.1635 57.9956 22.1642 57.9956 21C57.9956 22.1642 57.6075 23.1635 56.8313 24.0069ZM81 25.3545C82.1114 25.2995 83.0551 24.8503 83.8313 24.0069C84.6075 23.1635 84.9956 22.1642 84.9956 21C84.9956 22.1642 85.3837 23.1635 86.1599 24.0069C86.9361 24.8503 87.8798 25.2903 89 25.3545C88.2679 25.3911 87.5976 25.602 86.9802 26.0053C86.3716 26.3995 85.8864 26.9312 85.5248 27.5913C85.172 28.2513 84.9956 28.9572 84.9956 29.7273C84.9956 28.563 84.6075 27.5546 83.8313 26.7112C83.0551 25.8587 82.1114 25.4095 81 25.3545ZM136 36.3545C137.111 36.2995 138.055 35.8503 138.831 35.0069C139.607 34.1635 139.996 33.1642 139.996 32C139.996 33.1642 140.384 34.1635 141.16 35.0069C141.936 35.8503 142.88 36.2903 144 36.3545C143.268 36.3911 142.598 36.602 141.98 37.0053C141.372 37.3995 140.886 37.9312 140.525 38.5913C140.172 39.2513 139.996 39.9572 139.996 40.7273C139.996 39.563 139.607 38.5546 138.831 37.7112C138.055 36.8587 137.111 36.4095 136 36.3545ZM101.831 49.0069C101.055 49.8503 100.111 50.2995 99 50.3545C100.111 50.4095 101.055 50.8587 101.831 51.7112C102.607 52.5546 102.996 53.563 102.996 54.7273C102.996 53.9572 103.172 53.2513 103.525 52.5913C103.886 51.9312 104.372 51.3995 104.98 51.0053C105.598 50.602 106.268 50.3911 107 50.3545C105.88 50.2903 104.936 49.8503 104.16 49.0069C103.384 48.1635 102.996 47.1642 102.996 46C102.996 47.1642 102.607 48.1635 101.831 49.0069Z" fill="currentColor"></path></svg>
              </div>
              <div class="theme-switch__circle-container">
                <div class="theme-switch__sun-moon-container">
                  <div class="theme-switch__moon">
                    <div class="theme-switch__spot"></div>
                    <div class="theme-switch__spot"></div>
                    <div class="theme-switch__spot"></div>
                  </div>
                </div>
              </div>
            </div>
          </label>
        </div>
        </div>
        <a class="bar-site" hidden></a>
      </nav>
      <dialog class="knmenu" aria-label="KNmenu" aria-labelledby="kn-heading">
        <header class="head">
          <div class="top"><b>Kituwa Network</b></div>
          <button class="close" type="button" aria-label="Close directory">\u00d7</button>
          <div class="tabs" role="tablist" aria-label="Sections">
            <button class="tab is-active" type="button" role="tab" aria-selected="true" data-tab="network">Network</button>
            <button class="tab" type="button" role="tab" aria-selected="false" data-tab="admin" hidden>Admin</button>
          </div>
          <div class="account">
            <span class="who">Kituwa account</span>
            <a class="signin" href="https://auth.kituwa.com/login" target="_blank" rel="noopener" data-auth="signin">Sign in</a>
            <a href="https://auth.kituwa.com/welcome" target="_blank" rel="noopener" data-auth="signup">Create account</a>
            <a class="op" href="https://hub.kituwa.com/admin/login?next=%2Fnetwork%2Fwidgets%2F" target="_blank" rel="noopener">Operator</a>
          </div>
          <div class="alerts">
            <a class="alert alert-rec" href="https://bitwarden.com/" target="_blank" rel="noopener">
              <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false"><path d="M12 2l8 3v6c0 5-3.4 9.2-8 11-4.6-1.8-8-6-8-11V5l8-3z" fill="none" stroke="currentColor" stroke-width="1.7"/><path d="M12 7v7m-2.5-3.5H14" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"/></svg>
              <span><strong>Recommended · use a password manager</strong><small>Bitwarden or another open-source manager. One master password, unique logins everywhere.</small></span>
            </a>
            <a class="alert alert-premium" href="https://finance.kituwa.com/premium" target="_blank" rel="noopener">
              <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false"><path d="M4 10h16v10H4zM3 7h18v3H3zM12 7v13M12 7c-3 0-5-1.2-5-3s2-2 3.2-.7C11.2 4.4 12 7 12 7zm0 0c3 0 5-1.2 5-3s-2-2-3.2-.7C12.8 4.4 12 7 12 7z" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/></svg>
              <span><strong>Claim a $20 premium credit</strong><small>Can't afford premium? 20 spots, instant claim — spend the points you already have.</small></span>
            </a>
          </div>
          <div class="kn-qr" hidden>
            <img alt="Scan to sign in or create a Kituwa account" width="86" height="86" loading="lazy">
            <small>Scan with your phone to sign in or create an account</small>
          </div>
          <a class="kdrive-link" href="https://id.kituwa.com/kdrive" target="_blank" rel="noopener">Kdrive — 1 GB of your files, on every site</a>
          <h2 id="kn-heading"><img class="lockup" src="${LOCKUP}" alt="Explore our sites" width="108" height="30"><span class="h2text" hidden>Admin apps</span></h2>
          <div class="tools" hidden>
            <div class="tools-mount"><p class="tools-loading">Loading quick tools\u2026</p></div>
          </div>
          <div class="field">
            <input type="search" aria-label="Search sites" placeholder="Search sites or interests" autocomplete="off" spellcheck="false">
          </div>
          <div class="filters" role="group" aria-label="Filter by category"></div>
        </header>
        <div class="results" aria-live="polite"></div>
        <div class="detail" aria-live="polite"></div>
        <footer><a href="https://network.kituwa.com/">One premium account — every premium site</a></footer>
      </dialog>`;
    root.append(template.content);

    const find = (selector) => root.querySelector(selector);
    const dialog = find('dialog');
    const results = find('.results');
    const search = find('input');
    const openButton = find('.more');
    const filters = find('.filters');
    const account = find('.account');
    const tabs = find('.tabs');
    const tabNetwork = find('.tab[data-tab="network"]');
    const tabAdmin = find('.tab[data-tab="admin"]');
    const title = find('h2');
    const field = find('.field');
    const you = find('.you');
    const toolsWrap = find('.tools');
    const toolsMount = find('.tools-mount');
    let toolsEl = null;
    let toolsLoading = null;
    let activeTab = 'network';
    let profile = null;
    const detail = find('.detail');

    function onKituwaHost() {
      const host = location.hostname.toLowerCase();
      return host === 'kituwa.com' || host.endsWith('.kituwa.com');
    }

    function coinIcon() {
      const ns = 'http://www.w3.org/2000/svg';
      const svg = document.createElementNS(ns, 'svg');
      svg.setAttribute('viewBox', '0 0 16 16');
      svg.setAttribute('aria-hidden', 'true');
      svg.setAttribute('class', 'coin');
      const ring = document.createElementNS(ns, 'circle');
      ring.setAttribute('cx', '8');
      ring.setAttribute('cy', '8');
      ring.setAttribute('r', '6.4');
      ring.setAttribute('fill', 'none');
      ring.setAttribute('stroke', 'currentColor');
      ring.setAttribute('stroke-width', '1.5');
      const mark = document.createElementNS(ns, 'path');
      mark.setAttribute('d', 'M9.9 5.6c-2.2-1.1-3.7 0-3.7 1.3 0 1.6 3.7 1 3.7 2.6 0 1.3-1.5 2.4-3.7 1.3M8 4.3v7.4');
      mark.setAttribute('fill', 'none');
      mark.setAttribute('stroke', 'currentColor');
      mark.setAttribute('stroke-width', '1.4');
      mark.setAttribute('stroke-linecap', 'round');
      svg.append(ring, mark);
      return svg;
    }

    function signInHref() {
      return 'https://auth.kituwa.com/social/google?site=' + encodeURIComponent(location.href);
    }

    function renderYou() {
      if (!onKituwaHost()) { you.hidden = true; return; }
      you.replaceChildren();
      if (profile && profile.authenticated) {
        const link = document.createElement('a');
        link.className = 'you-card';
        link.href = profile.account_url || ACCOUNT_URL;
        link.title = (profile.name || 'Your account') + ' \u2014 your Kituwa Network account';
        const image = document.createElement('img');
        image.className = 'you-avatar';
        image.alt = '';
        image.width = 22;
        image.height = 22;
        image.src = profile.avatar_data || '';
        const name = document.createElement('span');
        name.className = 'you-name';
        name.textContent = profile.name || 'Your account';
        const coins = document.createElement('span');
        coins.className = 'you-coins';
        coins.title = 'KituwaCoin balance \u2014 one coin is one US dollar';
        coins.append(coinIcon());
        const amount = document.createElement('span');
        amount.textContent = profile.balance_display || '\u2014';
        coins.append(amount);
        link.append(image, name, coins);
        link.href = '#';
        link.addEventListener('click', (event) => { event.preventDefault(); toggleAccount(); });
        you.append(link);
      } else {
        const link = document.createElement('a');
        link.className = 'you-signin';
        link.href = signInHref();
        link.rel = 'nofollow';
        link.textContent = 'Sign in';
        you.append(link);
      }
      you.hidden = false;
    }

    let youRequested = false;
    async function loadYou() {
      if (youRequested || !onKituwaHost()) return;
      youRequested = true;
      try {
        const response = await fetch(ME_URL, {
          credentials: 'include', mode: 'cors', cache: 'no-store', signal: readTimeout(),
        });
        if (!response.ok) throw new Error('me ' + response.status);
        profile = await response.json();
      } catch {
        profile = null;
      }
      renderYou();
      renderSession();
    }

    function scheduleYou() {
      if (!onKituwaHost()) return;
      if (typeof window.requestIdleCallback === 'function') {
        window.requestIdleCallback(() => loadYou(), { timeout: 2000 });
      } else {
        setTimeout(loadYou, 300);
      }
    }

    function applyAccent(color) {
      if (!color || !/^[#a-zA-Z0-9(),.%\s-]+$/.test(color) || !CSS.supports('color', color)) return;
      try {
        const sheet = new CSSStyleSheet();
        sheet.replaceSync(`:host{--kn-color:${color}}`);
        root.adoptedStyleSheets = [...root.adoptedStyleSheets, sheet];
      } catch {}
    }
    if (!getComputedStyle(this).getPropertyValue('--kn-color').trim()) {
      const theme = document.querySelector('meta[name="theme-color"]')?.content?.trim();
      applyAccent(this.dataset.accent?.trim() || theme || '');
    }

    let fitSheet = null;
    function fitDialog() {
      try {
        if (!fitSheet) {
          fitSheet = new CSSStyleSheet();
          root.adoptedStyleSheets = [...root.adoptedStyleSheets, fitSheet];
        }
        const vv = window.visualViewport;
        const width = Math.round(Math.min(vv ? vv.width : window.innerWidth, 620));
        const height = Math.round((vv ? vv.height : window.innerHeight) * 0.88);
        fitSheet.replaceSync(
          `@media (max-width: 620px) { dialog { width: ${width}px !important; max-width: ${width}px !important; height: ${height}px !important; max-height: ${height}px !important; } }`
        );
      } catch {}
    }

    let sessionChecked = false;
    let sessionData = null;

    // Sign in and sign up open a focused Kituwa ID window. The page underneath
    // never reloads; the popup carries the passkey ceremony and the account
    // form. If a browser blocks the popup, a new tab is used instead.
    function openAuthWindow(kind) {
      const url = kind === 'signup'
        ? 'https://auth.kituwa.com/welcome'
        : 'https://auth.kituwa.com/login';
      const width = 480;
      const height = 780;
      let left = 0;
      let top = 0;
      try {
        left = Math.max(0, Math.round((window.screenX || 0) + ((window.outerWidth || width) - width) / 2));
        top = Math.max(0, Math.round((window.screenY || 0) + ((window.outerHeight || height) - height) / 2));
      } catch {}
      const features = `popup=yes,width=${width},height=${height},left=${left},top=${top},resizable=yes,scrollbars=yes`;
      let popup = null;
      try {
        popup = window.open(url, 'kituwa-auth', features);
      } catch {}
      if (!popup) {
        try { window.open(url, '_blank', 'noopener'); } catch {}
        return;
      }
      try { popup.focus(); } catch {}
    }

    function signedOutAccount() {
      const who = document.createElement('span');
      who.className = 'who';
      who.textContent = 'Kituwa account';
      const signin = document.createElement('a');
      signin.className = 'signin';
      signin.href = 'https://auth.kituwa.com/login';
      signin.target = '_blank';
      signin.rel = 'noopener';
      signin.dataset.auth = 'signin';
      signin.textContent = 'Sign in';
      const signup = document.createElement('a');
      signup.href = 'https://auth.kituwa.com/welcome';
      signup.target = '_blank';
      signup.rel = 'noopener';
      signup.dataset.auth = 'signup';
      signup.textContent = 'Create account';
      const op = document.createElement('a');
      op.className = 'op';
      op.href = ADMIN_LOGIN + '?next=' + encodeURIComponent('/network/widgets/');
      op.target = '_blank';
      op.rel = 'noopener';
      op.textContent = 'Operator';
      account.append(who, signin, signup, op);
    }

    function renderSession() {
      syncToolsOperator();
      const admin = Boolean(sessionData && sessionData.admin);
      tabAdmin.hidden = !admin;
      account.replaceChildren();
      if (admin) {
        const who = document.createElement('span');
        who.className = 'who';
        who.textContent = 'Operator';
        const link = document.createElement('a');
        link.href = sessionData.admin_url;
        link.target = '_blank';
        link.rel = 'noopener';
        link.textContent = 'Admin';
        account.append(who, link);
        return;
      }
      const me = (profile && profile.authenticated) ? profile : null;
      if (me || (sessionData && sessionData.authenticated)) {
        const who = document.createElement('span');
        who.className = 'who';
        if (me && me.avatar_data) {
          const image = document.createElement('img');
          image.className = 'who-avatar';
          image.src = me.avatar_data;
          image.alt = '';
          image.width = 20;
          image.height = 20;
          who.append(image);
        }
        const name = (me && me.name) || sessionData.name || 'Kituwa account';
        who.append(document.createTextNode('Signed in as ' + name));
        const link = document.createElement('a');
        link.href = (me && me.account_url) || sessionData.account_url;
        if (!me) { link.target = '_blank'; link.rel = 'noopener'; }
        link.textContent = 'Account';
        account.append(who, link);
        if (me) {
          const coins = document.createElement('span');
          coins.className = 'panel-coins';
          coins.title = 'KituwaCoin balance \u2014 one coin is one US dollar';
          coins.append(coinIcon(), document.createTextNode(me.balance_display || '\u2014'));
          account.append(coins);
        }
        return;
      }
      signedOutAccount();
    }

    function syncToolsOperator() {
      if (!toolsEl) return;
      const admin = Boolean(sessionData && sessionData.admin);
      toolsEl.setAttribute('data-operator', admin ? '1' : '0');
    }

    async function mountTools() {
      toolsWrap.hidden = activeTab === 'admin';
      if (toolsEl) {
        if (!toolsEl.hasUnsaved()) toolsEl.reload();
        return;
      }
      if (toolsLoading) return toolsLoading;
      toolsLoading = (async () => {
        try {
          await import(TOOLS_URL.href);
          const element = document.createElement('kituwa-tools');
          element.setAttribute('data-operator', sessionData && sessionData.admin ? '1' : '0');
          toolsMount.replaceChildren(element);
          toolsEl = element;
          syncToolsOperator();
          toolsWrap.hidden = activeTab === 'admin';
        } catch {
          toolsMount.replaceChildren();
          const note = document.createElement('p');
          note.className = 'tools-loading';
          note.textContent = 'Quick tools could not load. The full directory is below.';
          toolsMount.append(note);
        }
      })();
      return toolsLoading;
    }

    function closeTools() {
      if (!toolsEl) return true;
      if (typeof toolsEl.confirmClose !== 'function') return true;
      return toolsEl.confirmClose();
    }

    function renderAdminApps() {
      results.replaceChildren();
      const links = (sessionData && Array.isArray(sessionData.hotlinks)) ? sessionData.hotlinks : [];
      const note = document.createElement('p');
      note.className = 'admin-note';
      note.textContent = 'Only visible to you. These are the operator apps saved in the admin console.';
      const grid = document.createElement('div');
      grid.className = 'admin-apps';
      for (const item of links) {
        if (!item || typeof item.label !== 'string' || typeof item.url !== 'string') continue;
        const a = document.createElement('a');
        a.className = 'admin-app';
        a.href = item.url;
        a.target = '_blank';
        a.rel = 'noopener noreferrer';
        const strong = document.createElement('strong');
        strong.textContent = item.label;
        const small = document.createElement('small');
        try { small.textContent = new URL(item.url).hostname; } catch { small.textContent = item.url; }
        a.append(strong, small);
        grid.append(a);
      }
      results.append(note);
      if (links.length) results.append(grid);
      else {
        const empty = document.createElement('p');
        empty.className = 'empty';
        empty.textContent = 'No admin apps saved yet. Add them in the admin console.';
        results.append(empty);
      }
      if (sessionData && sessionData.admin_url) {
        const manage = document.createElement('a');
        manage.className = 'admin-manage';
        manage.href = sessionData.admin_url;
        manage.target = '_blank';
        manage.rel = 'noopener';
        manage.textContent = 'Manage this list in the admin console \u2192';
        results.append(manage);
      }
      results.scrollTop = 0;
    }

    function selectTab(name) {
      if (name === 'admin' && (!sessionData || !sessionData.admin)) name = 'network';
      activeTab = name;
      for (const tab of [tabNetwork, tabAdmin]) {
        const active = tab.dataset.tab === name;
        tab.classList.toggle('is-active', active);
        tab.setAttribute('aria-selected', String(active));
      }
      const onAdmin = name === 'admin';
      title.textContent = onAdmin ? 'Admin apps' : 'Explore the network';
      field.hidden = onAdmin;
      filters.hidden = onAdmin;
      toolsWrap.hidden = onAdmin || !toolsEl;
      if (onAdmin) { renderAdminApps(); return; }
      if (rows) render(); else loadCatalog();
    }

    tabNetwork.onclick = () => selectTab('network');
    tabAdmin.onclick = () => selectTab('admin');

    account.addEventListener('click', (event) => {
      const link = event.target.closest('a[data-auth]');
      if (!link) return;
      event.preventDefault();
      openAuthWindow(link.dataset.auth);
    });

    async function loadSession(force = false) {
      if (sessionChecked && !force) return;
      sessionChecked = true;
      try {
        const read = async (url) => {
          try {
            const response = await fetch(url, {
              credentials: 'include',
              mode: 'cors',
              cache: 'no-store',
              signal: readTimeout(),
            });
            return response.ok ? await response.json() : null;
          } catch {
            return null;
          }
        };
        let data = await read(HUB_SESSION);
        sessionData = (data && data.authenticated) ? data : null;
        renderSession();
        if (activeTab === 'admin' && sessionData && sessionData.admin) renderAdminApps();
      } catch {
        renderSession();
      }
    }

    // A host page can be wider than the phone's visual viewport; fitDialog
    // keeps the panel inside the visible screen.
    const current = (this.dataset.site || '').trim();
    let rows = null;
    let featured = [];
    let sponsored = [];
    let isAdmin = false;
    let loading = null;
    let adminChecked = false;
    let category = 'All';

    for (const name of CATEGORIES) {
      const button = document.createElement('button');
      button.type = 'button';
      button.textContent = name;
      button.setAttribute('aria-pressed', String(name === 'All'));
      button.onclick = () => {
        category = name;
        paintFilters();
        if (rows) render();
      };
      filters.append(button);
    }

    function fillSite() {
      const el = find('.bar-site');
      if (!el || !rows) return;
      const row = rows.find((r) => r.id === current) ||
        rows.find((r) => r.url.replace(/\/$/, '') === location.origin);
      if (!row) return;
      el.replaceChildren();
      el.href = row.url;
      if (row.icon) {
        const image = document.createElement('img');
        image.src = row.icon;
        image.alt = '';
        image.width = 34;
        image.height = 34;
        el.append(image);
      }
      const name = document.createElement('span');
      name.textContent = row.name;
      el.append(name);
      el.hidden = true;
      const brand = find('.brand-icon');
      if (brand && row.icon) { brand.src = row.icon; brand.classList.add('on'); }
    }

    function paintFilters() {
      for (const button of filters.children) {
        button.setAttribute('aria-pressed', String(button.textContent === category));
      }
    }

    function recordUse(id) {
      try {
        const raw = JSON.parse(localStorage.getItem(USAGE_KEY) || '[]');
        const list = Array.isArray(raw) ? raw : [];
        list.push({id, t: Date.now()});
        localStorage.setItem(USAGE_KEY, JSON.stringify(list.slice(-2000)));
      } catch {}
    }

    function usageCounts() {
      const counts = {};
      const cutoff = Date.now() - USAGE_WINDOW;
      for (const key of [USAGE_KEY, 'kituwa-start:usage:v1']) {
        try {
          const raw = JSON.parse(localStorage.getItem(key) || '[]');
          if (!Array.isArray(raw)) continue;
          for (const event of raw) {
            if (!event || typeof event.id !== 'string' || typeof event.t !== 'number') continue;
            if (event.t < cutoff) continue;
            counts[event.id] = (counts[event.id] || 0) + 1;
          }
        } catch {}
      }
      return counts;
    }

    function heatCloud(entries) {
      const counts = usageCounts();
      const used = entries.filter((row) => (counts[row.id] || 0) > 0);
      if (!used.length) return;
      const max = Math.max(...used.map((row) => counts[row.id]));
      used.sort((left, right) =>
        counts[right.id] - counts[left.id] || left.name.localeCompare(right.name)
      );
      const wrap = document.createElement('div');
      wrap.className = 'heat';
      for (const row of used) {
        const link = document.createElement('a');
        link.className = 'heat-word';
        link.href = row.url;
        link.textContent = row.name;
        const ratio = counts[row.id] / max;
        link.style.fontSize = (9 + Math.pow(ratio, 1.1) * 11).toFixed(1) + 'px';
        link.style.fontWeight = String(600 + Math.round(Math.pow(ratio, 0.8) * 200));
        link.title = `${row.name} \u2014 ${counts[row.id]} ${counts[row.id] === 1 ? 'open' : 'opens'} in 30 days`;
        link.addEventListener('click', () => recordUse(row.id));
        wrap.append(link);
      }
      results.append(heading('Heat \u00b7 your most used'), wrap);
    }

    function heading(text) {
      const h = document.createElement('h3');
      h.textContent = text;
      return h;
    }

    function card(row) {
      const wrap = document.createElement('div');
      wrap.className = 'card';
      const a = document.createElement('a');
      a.className = 'card-link';
      a.href = row.url;
      a.addEventListener('click', () => recordUse(row.id));
      const show = () => {
        if (!detail) return;
        detail.textContent = `${row.name} — ${row.description}`;
      };
      a.addEventListener('mouseenter', show);
      a.addEventListener('focus', show);
      const tile = document.createElement('span');
      tile.className = 'tile';
      tile.setAttribute('aria-hidden', 'true');
      if (row.icon) {
        const image = document.createElement('img');
        image.src = row.icon;
        image.alt = '';
        image.width = 28;
        image.height = 28;
        image.loading = 'lazy';
        image.onerror = () => { image.remove(); tile.textContent = row.name.slice(0, 1); };
        tile.append(image);
      } else {
        tile.textContent = row.name.slice(0, 1);
      }
      const label = document.createElement('span');
      const name = document.createElement('strong');
      name.textContent = row.name;
      if (row.badge) {
        const badge = document.createElement('span');
        badge.className = 'badge';
        badge.textContent = row.badge;
        name.append(' ', badge);
      }
      const description = document.createElement('small');
      description.textContent = row.description;
      label.append(name, description);
      a.append(tile, label);
      const slot = document.createElement('span');
      slot.className = 'pin-slot';
      if (isAdmin) {
        const pinned = featured.includes(row.id);
        const pin = document.createElement('button');
        pin.type = 'button';
        pin.className = 'pin';
        pin.dataset.pin = row.id;
        pin.setAttribute('aria-pressed', String(pinned));
        pin.setAttribute('aria-label', `${pinned ? 'Unpin' : 'Pin'} ${row.name} ${pinned ? 'from' : 'to'} Featured`);
        pin.title = pinned ? 'Unpin from Featured' : 'Pin to Featured';
        pin.textContent = '\u{1F4CC}';
        pin.onclick = (event) => { event.preventDefault(); togglePin(row, pin); };
        slot.append(pin);
      }
      wrap.append(a, slot);
      return wrap;
    }

    function group(title, entries) {
      if (!entries.length) return;
      const grid = document.createElement('div');
      grid.className = 'grid';
      for (const row of entries) grid.append(card(row));
      results.append(heading(title), grid);
    }

    function sponsoredGroup(entries) {
      const visible = entries.filter((row) => {
        try { return new URL(row.url).hostname !== location.hostname; } catch { return false; }
      });
      if (!visible.length) return;
      const grid = document.createElement('div');
      grid.className = 'grid';
      for (const row of visible) {
        const wrap = document.createElement('div');
        wrap.className = 'card sponsored-card';
        const a = document.createElement('a');
        a.className = 'card-link';
        a.href = row.url;
        a.rel = 'sponsored noopener';
        const tile = document.createElement('span');
        tile.className = 'tile';
        tile.setAttribute('aria-hidden', 'true');
        tile.textContent = row.name.slice(0, 1);
        const label = document.createElement('span');
        const name = document.createElement('strong');
        name.textContent = row.name;
        const badge = document.createElement('span');
        badge.className = 'sponsor-label';
        badge.textContent = row.status === 'paid'
          ? (row.days_left != null ? `Sponsored \u00b7 ${row.days_left}d` : 'Sponsored')
          : 'Requires approval';
        name.append(' ', badge);
        const description = document.createElement('small');
        description.textContent = row.description;
        label.append(name, description);
        a.append(tile, label);
        wrap.append(a);
        if (row.status !== 'paid' && row.cashapp_url) {
          const pay = document.createElement('a');
          pay.className = 'sponsor-pay';
          pay.href = row.cashapp_url;
          pay.rel = 'noopener';
          pay.textContent = `Pay $${row.price_usd ?? '0'} via Cash App`;
          wrap.append(pay);
        }
        grid.append(wrap);
      }
      const cta = document.createElement('a');
      cta.className = 'sponsor-cta';
      cta.href = 'https://sponsor.kituwa.com/?utm_source=network&utm_medium=bar';
      cta.textContent = 'Want to see your page here? \u2192';
      results.append(heading('Sponsored'), grid, cta);
    }

    function matches() {
      const query = search.value.trim().toLowerCase();
      return (rows || []).filter((row) =>
        row.id !== current
        && (category === 'All' || row.category === category)
        && `${row.name} ${row.category} ${row.description} ${row.url}`.toLowerCase().includes(query)
      );
    }

    function render() {
      if (!rows) return;
      const found = matches();
      const related = (rows.find((row) => row.id === current)?.related) || [];
      const defaultView = !search.value.trim() && category === 'All';
      const featuredRows = defaultView ? featured.map((id) => found.find((row) => row.id === id)).filter(Boolean) : [];
      const picks = defaultView ? related.map((id) => found.find((row) => row.id === id)).filter((row) => row && !featuredRows.includes(row)) : [];
      const shown = new Set([...featuredRows, ...picks]);
      results.replaceChildren();
      sponsoredGroup(sponsored);
      group('Featured', featuredRows);
      if (defaultView) heatCloud(found);
      group('Suggested for you', picks);
      group(defaultView ? 'Browse sites' : `Results \u00b7 ${found.length}`, found.filter((row) => !shown.has(row)));
      if (!found.length) {
        const empty = document.createElement('p');
        empty.className = 'empty';
        empty.textContent = 'No matching sites. Try another search or category.';
        results.append(empty);
      }
      results.scrollTop = 0;
      paintFilters();
    }

    function showError() {
      results.replaceChildren();
      const message = document.createElement('p');
      message.className = 'empty';
      message.textContent = 'The site menu could not load. Check your connection and try again.';
      const retry = document.createElement('button');
      retry.type = 'button';
      retry.className = 'retry';
      retry.textContent = 'Try again';
      retry.onclick = () => loadCatalog();
      const fallbackLink = document.createElement('a');
      fallbackLink.className = 'fallback';
      fallbackLink.href = directory.href;
      fallbackLink.textContent = 'Open the full directory';
      results.append(message, retry, fallbackLink);
    }

    function readTimeout() {
      if (typeof AbortSignal !== 'undefined' && AbortSignal.timeout) return AbortSignal.timeout(8000);
      const controller = new AbortController();
      setTimeout(() => controller.abort(), 8000);
      return controller.signal;
    }

    async function fetchCatalog() {
      const response = await fetch(new URL('catalog.json', directory), {
        credentials: 'omit', mode: 'cors', cache: 'no-cache', signal: readTimeout(),
      });
      if (!response.ok) throw new Error(`catalog ${response.status}`);
      const data = await response.json();
      if (!Array.isArray(data)) throw new Error('catalog is not a list');
      rows = data.filter((row) =>
        row && typeof row.id === 'string' && typeof row.name === 'string'
        && typeof row.category === 'string' && typeof row.description === 'string'
        && typeof row.url === 'string' && /^https:\/\//i.test(row.url)
      );
    }

    async function fetchSponsored() {
      try {
        const response = await fetch(new URL('sponsored.json', directory), {
          credentials: 'omit', mode: 'cors', cache: 'no-cache', signal: readTimeout(),
        });
        if (!response.ok) return;
        const data = await response.json();
        if (Array.isArray(data?.items)) {
          sponsored = data.items.filter((row) => row && typeof row.name === 'string' && typeof row.url === 'string');
        }
      } catch {}
    }

    async function fetchFeatured() {
      try {
        const response = await fetch(new URL('featured.json', directory), {
          credentials: 'omit', mode: 'cors', cache: 'no-cache', signal: readTimeout(),
        });
        if (!response.ok) return;
        const data = await response.json();
        if (Array.isArray(data?.ids)) featured = data.ids.filter((id) => typeof id === 'string');
      } catch {}
    }

    async function checkAdmin() {
      if (adminChecked) return;
      adminChecked = true;
      const host = location.hostname.toLowerCase();
      if (host !== 'kituwa.com' && !host.endsWith('.kituwa.com')) return;
      try {
        const response = await fetch(ADMIN_PINS, {
          credentials: 'include', mode: 'cors', cache: 'no-store', signal: readTimeout(),
        });
        if (!response.ok) return;
        const data = await response.json();
        if (data?.authenticated) {
          isAdmin = true;
          if (Array.isArray(data.ids)) featured = data.ids;
        }
      } catch {}
    }

    async function togglePin(row, button) {
      const pinned = !featured.includes(row.id);
      button.disabled = true;
      try {
        const response = await fetch(ADMIN_PINS, {
          method: 'POST', credentials: 'include', mode: 'cors',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({id: row.id, pinned}), signal: readTimeout(),
        });
        if (!response.ok) throw new Error(`pin ${response.status}`);
        const data = await response.json();
        if (Array.isArray(data.ids)) featured = data.ids;
        render();
        const next = results.querySelector(`button.pin[data-pin="${CSS.escape(row.id)}"]`);
        if (next) next.focus();
      } catch {
        button.disabled = false;
        const note = document.createElement('p');
        note.className = 'empty';
        note.textContent = 'The pin could not be saved. Sign in again and retry.';
        results.prepend(note);
      }
    }

    async function loadCatalog() {
      if (loading) return loading;
      results.setAttribute('aria-busy', 'true');
      results.replaceChildren();
      const note = document.createElement('p');
      note.className = 'empty';
      note.textContent = 'Loading sites\u2026';
      results.append(note);
      loading = Promise.allSettled([fetchCatalog(), fetchFeatured(), fetchSponsored(), checkAdmin()]).then(() => fillSite());
      await loading;
      loading = null;
      results.removeAttribute('aria-busy');
      if (!rows) { showError(); return; }
      render();
    }

    // Delegated: any click in the account chip area opens the menu, even if
    // the individual link handler was skipped by a stale render.
    root.addEventListener('click', (event) => {
      const hit = event.composedPath().find((el) => el && el.classList && el.classList.contains('you'));
      if (!hit) return;
      event.preventDefault();
      event.stopPropagation();
      toggleAccount();
    }, true);

    function toggleAccount() {
      const box = find('.acct-menu');
      if (!box) return;
      if (!box.hidden) { box.hidden = true; return; }
      const me = profile || {};
      find('.acct-name').textContent = me.name || 'Kituwa account';
      find('.acct-bal').textContent = me.balance_display || '';
      const qr = find('.acct-qr');
      qr.src = 'https://id.kituwa.com/bar/qr.svg?d=' +
        encodeURIComponent(me.account_url || ACCOUNT_URL) + '&s=5&b=1';
      box.hidden = false;
      setTimeout(() => {
        const close = (event) => {
          if (event.composedPath().includes(box)) return;
          box.hidden = true;
          document.removeEventListener('click', close, true);
        };
        document.addEventListener('click', close, true);
      }, 0);
    }

    function openPanel() {
      category = 'All';
      search.value = '';
      paintFilters();
      selectTab('network');
      dialog.showModal();
      fitDialog();
      loadSession(true).then(syncToolsOperator);
      mountTools();
      openButton.setAttribute('aria-expanded', 'true');
      search.focus({preventScroll: true});
      const qr = find('.kn-qr');
      if (qr) {
        qr.hidden = false;
        const image = qr.querySelector('img');
        if (image && !image.src) image.src = 'https://id.kituwa.com/bar/qr.svg?d=' + encodeURIComponent(location.href) + '&s=5&b=1';
      }
      if (!rows) loadCatalog();
      else {
        render();
        checkAdmin().then(() => { if (isAdmin) render(); });
      }
    }

    openButton.onclick = openPanel;
    const themeToggle = find('.theme-switch__checkbox');
    if (themeToggle) {
      const THEME_KEY = 'kituwa-network:theme';
      const THEME_STYLE = 'html.kn-dark{color-scheme:dark;background:#0c0e11!important}html.kn-dark body{background:#0c0e11!important;color:#e9e7e1!important}html.kn-dark body *{border-color:#2a2f36}html.kn-dark a{color:#9fd6b0}html.kn-dark img,html.kn-dark video,html.kn-dark svg{filter:none}';
      const applyTheme = (dark) => {
        document.documentElement.style.colorScheme = dark ? 'dark' : 'light';
        document.documentElement.classList.toggle('kn-dark', dark);
        let style = document.getElementById('kn-theme');
        if (!style) {
          style = document.createElement('style');
          style.id = 'kn-theme';
          style.textContent = THEME_STYLE;
          document.head.append(style);
        }
      };
      try { themeToggle.checked = localStorage.getItem(THEME_KEY) === 'dark'; } catch {}
      applyTheme(themeToggle.checked);
      themeToggle.onchange = () => {
        applyTheme(themeToggle.checked);
        try { localStorage.setItem(THEME_KEY, themeToggle.checked ? 'dark' : 'light'); } catch {}
      };
    }

    // Typing anywhere while the panel is open lands in the search field.
    document.addEventListener('keydown', (event) => {
      if (!dialog.open) return;
      if (event.metaKey || event.ctrlKey || event.altKey) return;
      const target = event.target;
      if (target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable)) return;
      if (event.key.length !== 1) return;
      event.preventDefault();
      search.focus({preventScroll: true});
      search.value += event.key;
      search.dispatchEvent(new Event('input', {bubbles: true}));
    });
    find('.close').onclick = () => {
      if (!closeTools()) return;
      dialog.close();
    };
    dialog.addEventListener('cancel', (event) => {
      if (!closeTools()) event.preventDefault();
    });
    dialog.addEventListener('close', () => {
      openButton.setAttribute('aria-expanded', 'false');
      openButton.focus();
    });
    dialog.addEventListener('click', (event) => {
      const rect = dialog.getBoundingClientRect();
      if (event.target === dialog && (event.clientX < rect.left || event.clientX > rect.right
          || event.clientY < rect.top || event.clientY > rect.bottom)) {
        if (closeTools()) dialog.close();
      }
    });
    search.addEventListener('input', render);
    window.addEventListener('resize', () => { if (dialog.open) fitDialog(); });
    window.visualViewport?.addEventListener('resize', () => { if (dialog.open) fitDialog(); });

    // The profile chip loads once the page is idle; the panel uses the same data.
    function scheduleCatalog() {
      if (rows || loading) return;
      const run = () => {
        if (rows) return;
        fetchCatalog().then(fillSite).catch(() => {});
      };
      if (typeof window.requestIdleCallback === 'function') {
        window.requestIdleCallback(run, { timeout: 2500 });
      } else {
        setTimeout(run, 600);
      }
    }

    scheduleYou();
    scheduleCatalog();

    // The operator session is checked only when the panel opens.
  }
});
